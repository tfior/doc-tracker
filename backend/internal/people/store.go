// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package people

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
	"github.com/tfior/doc-tracker/platform"
)

var (
	ErrNotFound = fmt.Errorf("person %w", platform.ErrNotFound)
)

const (
	pgFKViolation     = "23503"
	pgUniqueViolation = "23505"
)

type Store interface {
	VisibleParentIDs(ctx context.Context, personID string) ([]string, error)
	VisibleChildIDs(ctx context.Context, personID string) ([]string, error)
	DeletionImpact(ctx context.Context, caseID, personID string) (*DeletionImpact, error)
	TrashedDeletionImpact(ctx context.Context, caseID, personID string) (*DeletionImpact, error)
	LinksOf(ctx context.Context, caseID, personID string) ([]Relationship, error)
	Get(ctx context.Context, caseID, id string) (*Person, error)
	LogName(ctx context.Context, caseID, id string) (string, error)
	LockVisible(ctx context.Context, caseID, id string) error
	ListPeople(ctx context.Context, caseID string) ([]Person, error)
	CreatePerson(ctx context.Context, caseID, firstName, lastName string, input UpdatePersonInput) (*Person, error)
	UpdatePerson(ctx context.Context, caseID, personID string, input UpdatePersonInput) (*Person, error)
	DeletePerson(ctx context.Context, caseID, personID string) error
	LockPeople(ctx context.Context, ids ...string) error
	BumpVersions(ctx context.Context, caseID string, ids []string) error
	AddParent(ctx context.Context, caseID, personID, parentID string) (*Relationship, error)
	RemoveParent(ctx context.Context, caseID, personID, parentID string) error
	RequireVisible(ctx context.Context, caseID, personID string) error
	ChildWithFullParents(ctx context.Context, caseID, personID string) (string, error)
	Restore(ctx context.Context, caseID, id string) error
	PermanentDelete(ctx context.Context, caseID, id string) error
}

type store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) Store {
	return &store{db: db}
}

func (s *store) ListPeople(ctx context.Context, caseID string) ([]Person, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		SELECT `+personColumns+`
		FROM `+personTables+`
		WHERE people.id IN (SELECT id FROM visible_people WHERE case_id = $1)
		ORDER BY birth.event_date COLLATE "C" ASC NULLS LAST, people.created_at ASC, people.id ASC`,
		caseID)
	if err != nil {
		return nil, fmt.Errorf("query people: %w", err)
	}
	defer rows.Close()

	items := []Person{}
	for rows.Next() {
		p, err := scanPerson(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan person: %w", err)
		}
		items = append(items, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate people: %w", err)
	}

	return items, nil
}

func (s *store) CreatePerson(ctx context.Context, caseID, firstName, lastName string, input UpdatePersonInput) (*Person, error) {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		INSERT INTO people (case_id, first_name, last_name, notes)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text`,
		caseID, firstName, lastName,
		nullableToSQL(input.Notes),
	).Scan(&id)
	if err != nil {
		if isPGError(err, pgFKViolation) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("insert person: %w", err)
	}
	return s.getPerson(ctx, caseID, id)
}

func (s *store) UpdatePerson(ctx context.Context, caseID, personID string, input UpdatePersonInput) (*Person, error) {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE people SET
			first_name = COALESCE($3, first_name),
			last_name  = COALESCE($4, last_name),
			notes      = CASE WHEN $5 THEN $6 ELSE notes END,
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		personID, caseID,
		input.FirstName,
		input.LastName,
		input.Notes.Set, nullableToSQL(input.Notes),
	)
	if err != nil {
		return nil, fmt.Errorf("update person: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.getPerson(ctx, caseID, personID)
}

func (s *store) getPerson(ctx context.Context, caseID, personID string) (*Person, error) {
	row := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT `+personColumns+`
		FROM `+personTables+`
		WHERE people.id = $1 AND people.case_id = $2 AND people.deleted_at IS NULL`,
		personID, caseID,
	)
	p, err := scanPerson(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get person: %w", err)
	}
	return p, nil
}

// A person's birth and death are read from their birth and death life events
// that are not in the trash. There is at most one of each.
const personTables = `people
		LEFT JOIN life_events birth ON birth.person_id = people.id
			AND birth.event_type = 'birth' AND birth.deleted_at IS NULL
		LEFT JOIN life_events death ON death.person_id = people.id
			AND death.event_type = 'death' AND death.deleted_at IS NULL`

const personColumns = `
			people.id::text, people.case_id::text,
			people.first_name, people.last_name,
			birth.event_date, birth.event_date_qualifier::text, birth.event_date_end, birth.event_place,
			death.event_date, death.event_date_qualifier::text, death.event_date_end, death.event_place,
			people.notes,
			people.version, people.created_at, people.updated_at,
			ARRAY(SELECT pr.parent_id::text FROM person_relationships pr JOIN visible_people pa ON pa.id = pr.parent_id WHERE pr.person_id = people.id ORDER BY pr.parent_id) AS parent_ids`

// scanPerson reads the columns of personColumns, using the scan function of
// either *sql.Row or *sql.Rows.
func scanPerson(scan func(...any) error) (*Person, error) {
	var p Person
	var birthDate, deathDate [3]sql.NullString
	var birthPlace, deathPlace, notes sql.NullString
	var parentIDs pq.StringArray
	if err := scan(
		&p.ID, &p.CaseID,
		&p.FirstName, &p.LastName,
		&birthDate[0], &birthDate[1], &birthDate[2], &birthPlace,
		&deathDate[0], &deathDate[1], &deathDate[2], &deathPlace,
		&notes,
		&p.Version, &p.CreatedAt, &p.UpdatedAt,
		&parentIDs,
	); err != nil {
		return nil, err
	}
	p.BirthDate = platform.ScanQualifiedDate(birthDate[0], birthDate[1], birthDate[2])
	p.DeathDate = platform.ScanQualifiedDate(deathDate[0], deathDate[1], deathDate[2])
	p.BirthPlace = nullable(birthPlace)
	p.DeathPlace = nullable(deathPlace)
	p.Notes = nullable(notes)
	p.ParentIDs = toStringSlice(parentIDs)
	return &p, nil
}

func (s *store) DeletePerson(ctx context.Context, caseID, personID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE people SET deleted_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		personID, caseID,
	)
	if err != nil {
		return fmt.Errorf("soft-delete person: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddParent links a parent to a person. The caller must already hold locks on
// both people (LockPeople), so the checks and the insert see the same state.
func (s *store) AddParent(ctx context.Context, caseID, personID, parentID string) (*Relationship, error) {
	conn := platform.Conn(ctx, s.db)

	// A loop would form if the new parent already descends from the person.
	// Every link counts, including those to trashed people, because a trashed
	// person can be restored.
	var loop bool
	if err := conn.QueryRowContext(ctx, `
		WITH RECURSIVE descendants(id) AS (
			SELECT $1::uuid
			UNION
			SELECT pr.person_id FROM person_relationships pr
			JOIN descendants d ON pr.parent_id = d.id
		)
		SELECT EXISTS (SELECT 1 FROM descendants WHERE id = $2::uuid)`,
		personID, parentID,
	).Scan(&loop); err != nil {
		return nil, fmt.Errorf("check for loop: %w", err)
	}
	if loop {
		return nil, platform.Conflict("This link would make a person their own ancestor.")
	}

	// Only visible parents count towards the limit.
	var parentCount int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM person_relationships pr
		JOIN visible_people ap ON ap.id = pr.parent_id
		WHERE pr.person_id = $1`,
		personID,
	).Scan(&parentCount); err != nil {
		return nil, fmt.Errorf("count parents: %w", err)
	}
	if parentCount >= 2 {
		return nil, platform.Conflict("A person can have at most two parents. Remove a parent link first.")
	}

	_, err := conn.ExecContext(ctx,
		`INSERT INTO person_relationships (person_id, parent_id, case_id) VALUES ($1, $2, $3)`,
		personID, parentID, caseID,
	)
	if err != nil {
		if isPGError(err, pgUniqueViolation) {
			return nil, platform.Conflict("This parent link already exists.")
		}
		return nil, fmt.Errorf("insert relationship: %w", err)
	}
	return &Relationship{PersonID: personID, ParentID: parentID, CaseID: caseID}, nil
}

func (s *store) RemoveParent(ctx context.Context, caseID, personID, parentID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`DELETE FROM person_relationships WHERE person_id = $1 AND parent_id = $2 AND case_id = $3`,
		personID, parentID, caseID,
	)
	if err != nil {
		return fmt.Errorf("delete relationship: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// nullable turns a scanned NullString into an optional string: nil for null.
func nullable(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

func toStringSlice(a pq.StringArray) []string {
	if a == nil {
		return []string{}
	}
	return []string(a)
}

func nullableToSQL(f platform.NullString) sql.NullString {
	return sql.NullString{String: f.Value, Valid: f.Valid}
}

func isPGError(err error, code string) bool {
	var pgErr *pq.Error
	return errors.As(err, &pgErr) && string(pgErr.Code) == code
}

// RequireVisible returns ErrNotFound unless the person is visible: not in the
// trash and not in a trashed case. It locks the person and their case until
// the transaction ends, so neither can be trashed while a write that depends
// on them is in progress.
func (s *store) RequireVisible(ctx context.Context, caseID, personID string) error {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT id::text FROM visible_people WHERE id = $1 AND case_id = $2 FOR SHARE`,
		personID, caseID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("verify person: %w", err)
	}
	return nil
}

// ChildWithFullParents returns the name of a child of the trashed person who
// already has two visible parents, so restoring the person would give them a
// third. It returns "" when there is none.
func (s *store) ChildWithFullParents(ctx context.Context, caseID, personID string) (string, error) {
	// Lock the children, as adding a parent does, so two restores running at
	// once cannot both pass this check for the same child.
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM people WHERE id IN (SELECT person_id FROM person_relationships WHERE parent_id = $1)
		 ORDER BY id FOR UPDATE`, personID); err != nil {
		return "", fmt.Errorf("lock children: %w", err)
	}
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT c.first_name || ' ' || c.last_name
		FROM person_relationships pr
		JOIN people c ON c.id = pr.person_id
		WHERE pr.parent_id = $1 AND pr.case_id = $2
		  AND (SELECT COUNT(*) FROM person_relationships pr2
		       JOIN visible_people ap ON ap.id = pr2.parent_id
		       WHERE pr2.person_id = pr.person_id AND pr2.parent_id <> $1) >= 2
		ORDER BY c.last_name, c.first_name
		LIMIT 1`,
		personID, caseID,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("check children's parents: %w", err)
	}
	return name, nil
}

func (s *store) Restore(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE people SET deleted_at = NULL, version = version + 1 WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("restore person: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

func (s *store) PermanentDelete(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`DELETE FROM people WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("permanent delete person: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

// LockVisible takes an exclusive lock on a row about to be changed, then checks
// that it is visible. Taking the exclusive lock first means simultaneous writes
// to the same row wait for each other instead of deadlocking.
func (s *store) LockVisible(ctx context.Context, caseID, id string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM people WHERE id = $1 FOR NO KEY UPDATE`, id); err != nil {
		return fmt.Errorf("lock people: %w", err)
	}
	return s.RequireVisible(ctx, caseID, id)
}

// LockPeople takes exclusive locks on people, always in the same order, so that
// concurrent changes to family links involving any of them run one at a time.
// Without this, two requests could each see one parent and both add a second,
// or two opposite links could together form a loop.
func (s *store) LockPeople(ctx context.Context, ids ...string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM people WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE`,
		pq.Array(ids)); err != nil {
		return fmt.Errorf("lock people: %w", err)
	}
	return nil
}

// Get returns a visible record, for the "before" side of an update's log entry.
func (s *store) Get(ctx context.Context, caseID, id string) (*Person, error) {
	return s.getPerson(ctx, caseID, id)
}

// LogName is the record's name for the activity log. It reads trashed records
// too, so restores and permanent deletes can be named.
func (s *store) LogName(ctx context.Context, caseID, id string) (string, error) {
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT first_name || ' ' || last_name FROM people WHERE id = $1 AND case_id = $2`, id, caseID,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("log name: %w", err)
	}
	return name, nil
}

// LinksOf returns every parent link a person is part of, as child or parent.
func (s *store) LinksOf(ctx context.Context, caseID, personID string) ([]Relationship, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		SELECT person_id::text, parent_id::text FROM person_relationships
		WHERE case_id = $1 AND (person_id = $2 OR parent_id = $2)
		ORDER BY person_id, parent_id`, caseID, personID)
	if err != nil {
		return nil, fmt.Errorf("links of person: %w", err)
	}
	defer rows.Close()
	links := []Relationship{}
	for rows.Next() {
		r := Relationship{CaseID: caseID}
		if err := rows.Scan(&r.PersonID, &r.ParentID); err != nil {
			return nil, fmt.Errorf("links of person: %w", err)
		}
		links = append(links, r)
	}
	return links, rows.Err()
}

// VisibleParentIDs returns the person's visible parents: the links a user sees.
func (s *store) VisibleParentIDs(ctx context.Context, personID string) ([]string, error) {
	return s.ids(ctx, `
		SELECT pr.parent_id::text FROM person_relationships pr
		JOIN visible_people ap ON ap.id = pr.parent_id
		WHERE pr.person_id = $1`, personID)
}

// VisibleChildIDs returns the person's visible children: the links a user sees.
func (s *store) VisibleChildIDs(ctx context.Context, personID string) ([]string, error) {
	return s.ids(ctx, `
		SELECT pr.person_id::text FROM person_relationships pr
		JOIN visible_people ap ON ap.id = pr.person_id
		WHERE pr.parent_id = $1`, personID)
}

func (s *store) ids(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query ids: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// DeletionImpact counts what is visible beneath a person and would go with
// them: their visible life events, documents, and the claim lines whose path
// includes them.
// A shared marriage goes only when its other spouse is no longer visible
// (domain-model.md, rule 26): it is counted for whichever spouse leaves last.
func (s *store) DeletionImpact(ctx context.Context, caseID, personID string) (*DeletionImpact, error) {
	var d DeletionImpact
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		WITH going AS (
			SELECT le.id FROM life_events le
			WHERE le.id IN (SELECT id FROM visible_life_events WHERE case_id = $1)
			  AND ((le.person_id = $2
			        AND NOT EXISTS (SELECT 1 FROM visible_people sp WHERE sp.id = le.spouse_person_id))
			    OR (le.spouse_person_id = $2
			        AND NOT EXISTS (SELECT 1 FROM visible_people op WHERE op.id = le.person_id)))
		)
		SELECT
			(SELECT COUNT(*) FROM going),
			(SELECT COUNT(*) FROM visible_documents d
			 WHERE d.case_id = $1
			   AND ((d.life_event_id IS NULL AND d.person_id = $2) OR d.life_event_id IN (SELECT id FROM going))),
			COUNT(l.id), COUNT(l.id) FILTER (WHERE l.root_person_id = c.pursued_root_person_id),
			(SELECT COUNT(*) FROM application_applicants WHERE person_id = $2)
		FROM cases c
		LEFT JOIN visible_claim_lines l ON l.case_id = c.id
			AND l.id IN (SELECT claim_line_id FROM claim_line_members WHERE person_id = $2)
		WHERE c.id = $1`,
		caseID, personID,
	).Scan(&d.LifeEvents, &d.Documents, &d.ClaimLines, &d.PursuedClaimLines, &d.Applications)
	if err != nil {
		return nil, fmt.Errorf("deletion impact: %w", err)
	}
	return &d, nil
}

// TrashedDeletionImpact counts everything a permanent delete of a person in the
// trash would remove: all their life events, documents, and the claim lines
// whose path includes them, including any moved to the trash separately. Shared
// marriages pass to the other spouse, so they and their documents are left
// out. None of the lines is pursued: they are all hidden or in the trash. It
// returns ErrNotFound unless the person is itself in the trash.
func (s *store) TrashedDeletionImpact(ctx context.Context, caseID, personID string) (*DeletionImpact, error) {
	var d DeletionImpact
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*) FROM life_events WHERE person_id = p.id AND spouse_person_id IS NULL),
			(SELECT COUNT(*) FROM documents d WHERE d.person_id = p.id
			   AND NOT EXISTS (SELECT 1 FROM life_events le
			                   WHERE le.id = d.life_event_id AND le.spouse_person_id IS NOT NULL)),
			(SELECT COUNT(*) FROM claim_line_members WHERE person_id = p.id),
			(SELECT COUNT(*) FROM application_applicants WHERE person_id = p.id)
		FROM people p
		WHERE p.id = $2 AND p.case_id = $1 AND p.deleted_at IS NOT NULL`,
		caseID, personID,
	).Scan(&d.LifeEvents, &d.Documents, &d.ClaimLines, &d.Applications)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("deletion impact: %w", err)
	}
	return &d, nil
}

// BumpVersions records a change to each of these people, for a family link
// added to or removed from them by an edit of someone else.
func (s *store) BumpVersions(ctx context.Context, caseID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE people SET updated_at = NOW(), version = version + 1 WHERE case_id = $1 AND id = ANY($2)`,
		caseID, pq.Array(ids)); err != nil {
		return fmt.Errorf("bump versions: %w", err)
	}
	return nil
}
