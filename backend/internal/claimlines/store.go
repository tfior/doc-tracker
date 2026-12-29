// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package claimlines

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/tfior/doc-tracker/platform"
)

var ErrNotFound = fmt.Errorf("claim line %w", platform.ErrNotFound)

var validStatuses = map[string]bool{
	"not_yet_researched": true,
	"researching":        true,
	"paused":             true,
	"ineligible":         true,
	"eligible":           true,
}

type Store interface {
	IDsWithPerson(ctx context.Context, caseID, personID string) ([]string, error)
	Paths(ctx context.Context, applicantID, rootID string) ([][]string, error)
	FindPair(ctx context.Context, applicantID, rootID string) (id string, visible bool, err error)
	LinesUsingLink(ctx context.Context, caseID, childID, parentID string) ([]string, error)
	HiddenOnPath(ctx context.Context, lineID string) ([]string, error)
	PathIntact(ctx context.Context, lineID string) (bool, error)
	DeleteWithPerson(ctx context.Context, caseID, personID string) error
	Get(ctx context.Context, caseID, id string) (*ClaimLine, error)
	LogName(ctx context.Context, caseID, id string) (string, error)
	LockVisible(ctx context.Context, caseID, id string) error
	ListClaimLines(ctx context.Context, caseID string) ([]ClaimLine, error)
	CreateClaimLine(ctx context.Context, caseID string, input CreateClaimLineInput) (*ClaimLine, error)
	UpdateClaimLine(ctx context.Context, caseID, lineID string, status *string, notes platform.NullString) (*ClaimLine, error)
	DeleteClaimLine(ctx context.Context, caseID, lineID string) error
	RequireVisible(ctx context.Context, caseID, lineID string) error
	TrashedPair(ctx context.Context, caseID, lineID string) (applicantID, rootID string, err error)
	Restore(ctx context.Context, caseID, id string) error
	PermanentDelete(ctx context.Context, caseID, id string) error
}

type store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) Store {
	return &store{db: db}
}

func (s *store) ListClaimLines(ctx context.Context, caseID string) ([]ClaimLine, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		SELECT `+claimLineColumns+`
		FROM claim_lines
		WHERE id IN (SELECT id FROM visible_claim_lines WHERE case_id = $1)
		ORDER BY created_at ASC, id ASC`,
		caseID)
	if err != nil {
		return nil, fmt.Errorf("query claim lines: %w", err)
	}
	defer rows.Close()

	items := []ClaimLine{}
	for rows.Next() {
		cl, err := scanClaimLine(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan claim line: %w", err)
		}
		items = append(items, *cl)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate claim lines: %w", err)
	}

	return items, nil
}

// CreateClaimLine saves a claim line and its path, which must be given.
func (s *store) CreateClaimLine(ctx context.Context, caseID string, input CreateClaimLineInput) (*ClaimLine, error) {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		INSERT INTO claim_lines (case_id, applicant_person_id, root_person_id, status, notes)
		VALUES ($1, $2, $3, $4::claim_line_status, $5)
		RETURNING id::text`,
		caseID, input.ApplicantPersonID, input.RootPersonID, input.Status, nullToSQL(input.Notes),
	).Scan(&id)
	if err != nil {
		return nil, fmt.Errorf("insert claim line: %w", err)
	}
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		INSERT INTO claim_line_members (claim_line_id, person_id, position)
		SELECT $1, person_id, ordinality - 1 FROM unnest($2::uuid[]) WITH ORDINALITY AS path(person_id, ordinality)`,
		id, pq.Array(input.Path)); err != nil {
		return nil, fmt.Errorf("insert claim line path: %w", err)
	}

	return s.getClaimLine(ctx, caseID, id)
}

func (s *store) UpdateClaimLine(ctx context.Context, caseID, lineID string, status *string, notes platform.NullString) (*ClaimLine, error) {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE claim_lines SET
			status     = COALESCE($3::claim_line_status, status),
			notes      = CASE WHEN $4 THEN $5 ELSE notes END,
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		lineID, caseID,
		status,
		notes.Set, nullToSQL(notes),
	)
	if err != nil {
		return nil, fmt.Errorf("update claim line: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}

	return s.getClaimLine(ctx, caseID, lineID)
}

func (s *store) DeleteClaimLine(ctx context.Context, caseID, lineID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE claim_lines SET deleted_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		lineID, caseID,
	)
	if err != nil {
		return fmt.Errorf("soft-delete claim line: %w", err)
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

func (s *store) getClaimLine(ctx context.Context, caseID, lineID string) (*ClaimLine, error) {
	row := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT `+claimLineColumns+`
		FROM claim_lines
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		lineID, caseID,
	)
	cl, err := scanClaimLine(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get claim line: %w", err)
	}
	return cl, nil
}

// claimLineColumns are the columns of a ClaimLine from the claim_lines table,
// in the order scanClaimLine reads them.
const claimLineColumns = `
			id::text, case_id::text, applicant_person_id::text, root_person_id::text,
			ARRAY(SELECT m.person_id::text FROM claim_line_members m
			      WHERE m.claim_line_id = claim_lines.id ORDER BY m.position),
			EXISTS (SELECT 1 FROM cases c
			        WHERE c.id = claim_lines.case_id AND c.pursued_root_person_id = claim_lines.root_person_id),
			status::text, notes, version, created_at, updated_at`

func scanClaimLine(scan func(...any) error) (*ClaimLine, error) {
	var cl ClaimLine
	var notes sql.NullString
	if err := scan(
		&cl.ID, &cl.CaseID, &cl.ApplicantPersonID, &cl.RootPersonID, (*pq.StringArray)(&cl.Path), &cl.Pursued, &cl.Status, &notes,
		&cl.Version, &cl.CreatedAt, &cl.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if notes.Valid {
		cl.Notes = &notes.String
	}
	return &cl, nil
}

func nullToSQL(f platform.NullString) sql.NullString {
	return sql.NullString{String: f.Value, Valid: f.Valid}
}

func (s *store) Restore(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE claim_lines SET deleted_at = NULL, version = version + 1 WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("restore claim line: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

func (s *store) PermanentDelete(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`DELETE FROM claim_lines WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("permanent delete claim line: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

// RequireVisible returns ErrNotFound unless the claim line is visible: not in
// the trash, and everyone on its path visible. It locks the line, its root ancestor
// and its case until the transaction ends.
func (s *store) RequireVisible(ctx context.Context, caseID, lineID string) error {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT id::text FROM visible_claim_lines WHERE id = $1 AND case_id = $2 FOR SHARE`,
		lineID, caseID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("verify claim line: %w", err)
	}
	return nil
}

// TrashedPair returns the applicant and root ancestor of a claim line that is
// in the trash, or ErrNotFound if the line is not in the trash.
func (s *store) TrashedPair(ctx context.Context, caseID, lineID string) (applicantID, rootID string, err error) {
	err = platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT applicant_person_id::text, root_person_id::text FROM claim_lines
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		lineID, caseID,
	).Scan(&applicantID, &rootID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("get trashed claim line: %w", err)
	}
	return applicantID, rootID, nil
}

// LockVisible takes an exclusive lock on a row about to be changed, then checks
// that it is visible. Taking the exclusive lock first means simultaneous writes
// to the same row wait for each other instead of deadlocking.
func (s *store) LockVisible(ctx context.Context, caseID, id string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM claim_lines WHERE id = $1 FOR NO KEY UPDATE`, id); err != nil {
		return fmt.Errorf("lock claim_lines: %w", err)
	}
	return s.RequireVisible(ctx, caseID, id)
}

// Get returns a visible record, for the "before" side of an update's log entry.
func (s *store) Get(ctx context.Context, caseID, id string) (*ClaimLine, error) {
	return s.getClaimLine(ctx, caseID, id)
}

// LogName is the record's name for the activity log. It reads trashed records
// too, so restores and permanent deletes can be named.
func (s *store) LogName(ctx context.Context, caseID, id string) (string, error) {
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT `+lineName+`
		FROM `+lineNameTables+`
		WHERE cl.id = $1 AND cl.case_id = $2`, id, caseID,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("log name: %w", err)
	}
	return name, nil
}

// A claim line is named by its applicant and root ancestor.
const (
	lineName = `'Claim line for ' || a.first_name || ' ' || a.last_name || ' through ' || r.first_name || ' ' || r.last_name`

	lineNameTables = `claim_lines cl
		JOIN people a ON a.id = cl.applicant_person_id
		JOIN people r ON r.id = cl.root_person_id`
)

// Paths returns every path of parent links from a root ancestor down to an
// applicant, each from the root ancestor to the applicant, shortest first. Only
// visible people are considered. Links cannot form a loop, so it always ends.
func (s *store) Paths(ctx context.Context, applicantID, rootID string) ([][]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		WITH RECURSIVE up(person_id, path) AS (
			SELECT id, ARRAY[id] FROM visible_people WHERE id = $1
			UNION ALL
			SELECT pr.parent_id, pr.parent_id || up.path
			FROM up
			JOIN person_relationships pr ON pr.person_id = up.person_id
			JOIN visible_people p ON p.id = pr.parent_id
			WHERE up.person_id <> $2
		)
		SELECT path::text[] FROM up WHERE person_id = $2
		ORDER BY cardinality(path), path`, applicantID, rootID)
	if err != nil {
		return nil, fmt.Errorf("find paths: %w", err)
	}
	defer rows.Close()
	paths := [][]string{}
	for rows.Next() {
		var path pq.StringArray
		if err := rows.Scan(&path); err != nil {
			return nil, fmt.Errorf("scan path: %w", err)
		}
		paths = append(paths, path)
	}
	return paths, rows.Err()
}

// FindPair returns the claim line, other than a trashed one, for an applicant
// and root ancestor, and whether it is visible. The ID is empty if there is none.
func (s *store) FindPair(ctx context.Context, applicantID, rootID string) (id string, visible bool, err error) {
	err = platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT id::text, id IN (SELECT id FROM visible_claim_lines) FROM claim_lines
		WHERE applicant_person_id = $1 AND root_person_id = $2 AND deleted_at IS NULL`,
		applicantID, rootID).Scan(&id, &visible)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("find claim line for pair: %w", err)
	}
	return id, visible, nil
}

// LinesUsingLink returns the names of the claim lines, other than trashed ones,
// whose path goes from this parent to this child.
func (s *store) LinesUsingLink(ctx context.Context, caseID, childID, parentID string) ([]string, error) {
	return s.strings(ctx, `
		SELECT `+lineName+`
			|| CASE WHEN cl.id IN (SELECT id FROM visible_claim_lines) THEN ''
			   ELSE ' (hidden while someone on its path is in the trash)' END
		FROM `+lineNameTables+`
		JOIN claim_line_members parent ON parent.claim_line_id = cl.id AND parent.person_id = $3
		JOIN claim_line_members child ON child.claim_line_id = cl.id AND child.person_id = $2
			AND child.position = parent.position + 1
		WHERE cl.case_id = $1 AND cl.deleted_at IS NULL
		ORDER BY 1`, caseID, childID, parentID)
}

// HiddenOnPath returns the names of the people on a claim line's path who are
// in the trash.
func (s *store) HiddenOnPath(ctx context.Context, lineID string) ([]string, error) {
	return s.strings(ctx, `
		SELECT p.first_name || ' ' || p.last_name
		FROM claim_line_members m JOIN people p ON p.id = m.person_id
		WHERE m.claim_line_id = $1 AND p.id NOT IN (SELECT id FROM visible_people)
		ORDER BY m.position`, lineID)
}

// PathIntact reports whether every parent link on a claim line's path still exists.
func (s *store) PathIntact(ctx context.Context, lineID string) (bool, error) {
	var intact bool
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT NOT EXISTS (
			SELECT 1 FROM claim_line_members parent
			JOIN claim_line_members child ON child.claim_line_id = parent.claim_line_id
				AND child.position = parent.position + 1
			WHERE parent.claim_line_id = $1
			  AND NOT EXISTS (SELECT 1 FROM person_relationships pr
			                  WHERE pr.person_id = child.person_id AND pr.parent_id = parent.person_id))`,
		lineID).Scan(&intact)
	if err != nil {
		return false, fmt.Errorf("check claim line path: %w", err)
	}
	return intact, nil
}

// IDsWithPerson returns the IDs of the claim lines whose path includes a
// person, trashed ones included.
func (s *store) IDsWithPerson(ctx context.Context, caseID, personID string) ([]string, error) {
	return s.strings(ctx, `
		SELECT id::text FROM claim_lines
		WHERE case_id = $1 AND id IN (SELECT claim_line_id FROM claim_line_members WHERE person_id = $2)
		ORDER BY id`, caseID, personID)
}

// DeleteWithPerson permanently deletes the claim lines IDsWithPerson returns.
func (s *store) DeleteWithPerson(ctx context.Context, caseID, personID string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		DELETE FROM claim_lines
		WHERE case_id = $1 AND id IN (SELECT claim_line_id FROM claim_line_members WHERE person_id = $2)`,
		caseID, personID); err != nil {
		return fmt.Errorf("delete claim lines with person: %w", err)
	}
	return nil
}

// strings runs a query that returns one text column.
func (s *store) strings(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query claim lines: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan claim lines: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
