// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package cases

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/tfior/doc-tracker/platform"
)

var ErrNotFound = fmt.Errorf("case %w", platform.ErrNotFound)

type Store interface {
	Get(ctx context.Context, caseID string) (*Case, error)
	LogName(ctx context.Context, caseID string) (string, error)
	ListCases(ctx context.Context, f ListFilter, page, perPage int) ([]Case, int, error)
	GetCase(ctx context.Context, caseID string) (*CaseDetail, error)
	CreateCase(ctx context.Context, title string, notes platform.NullString) (*Case, error)
	UpdateCase(ctx context.Context, caseID string, input UpdateCaseInput) (*Case, error)
	SetArchived(ctx context.Context, caseID string, archived bool) (*Case, error)
	DeleteCase(ctx context.Context, caseID string) error
	RequireVisible(ctx context.Context, caseID string) error
	RequireActive(ctx context.Context, caseID string) error
	RequireNotArchived(ctx context.Context, caseID string) error
	Lock(ctx context.Context, caseID string) error
	HasVisibleLineTo(ctx context.Context, caseID, personID string) (bool, error)
	RestoreCase(ctx context.Context, caseID string) error
	PermanentDeleteCase(ctx context.Context, caseID string) error
}

type store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) Store {
	return &store{db: db}
}

// caseColumns are the columns of a Case, in the order scanCase reads them.
const caseColumns = `id::text, title, status::text, notes, pursued_root_person_id::text, archived_at, version, created_at, updated_at`

// scanCase reads caseColumns, then any further columns into extra.
func scanCase(scan func(...any) error, c *Case, extra ...any) error {
	return scan(append([]any{&c.ID, &c.Title, &c.Status, &c.Notes, &c.PursuedRootPersonID, &c.ArchivedAt,
		&c.Version, &c.CreatedAt, &c.UpdatedAt}, extra...)...)
}

// queryCase runs a query that returns one case's caseColumns, or none.
func (s *store) queryCase(ctx context.Context, what, query string, args ...any) (*Case, error) {
	var c Case
	err := scanCase(platform.Conn(ctx, s.db).QueryRowContext(ctx, query, args...).Scan, &c)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return &c, nil
}

// ListCases returns a page of the cases that match a filter, and how many
// match in all. The title is searched as plain text: it has no wildcards.
func (s *store) ListCases(ctx context.Context, f ListFilter, page, perPage int) ([]Case, int, error) {
	const matching = `
		FROM cases
		WHERE id IN (SELECT id FROM visible_cases)
		  AND (archived_at IS NOT NULL) = $1
		  AND ($2 = '' OR status::text = $2)
		  AND STRPOS(LOWER(title), LOWER($3)) > 0`
	conn := platform.Conn(ctx, s.db)
	var total int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*)`+matching, f.Archived, f.Status, f.Title).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count cases: %w", err)
	}
	rows, err := conn.QueryContext(ctx, `SELECT `+caseColumns+matching+`
		ORDER BY created_at DESC, id DESC
		LIMIT $4 OFFSET $5`,
		f.Archived, f.Status, f.Title, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, fmt.Errorf("query cases: %w", err)
	}
	defer rows.Close()

	items := []Case{}
	for rows.Next() {
		var c Case
		if err := scanCase(rows.Scan, &c); err != nil {
			return nil, 0, fmt.Errorf("scan case: %w", err)
		}
		items = append(items, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate cases: %w", err)
	}
	return items, total, nil
}

func (s *store) GetCase(ctx context.Context, caseID string) (*CaseDetail, error) {
	var d CaseDetail
	sum := &d.ClaimLineSummary
	err := scanCase(platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT `+caseColumns+`, l.*
		FROM cases
		CROSS JOIN LATERAL (
			SELECT
				COUNT(*),
				COUNT(*) FILTER (WHERE cl.status = 'not_yet_researched'),
				COUNT(*) FILTER (WHERE cl.status = 'researching'),
				COUNT(*) FILTER (WHERE cl.status = 'paused'),
				COUNT(*) FILTER (WHERE cl.status = 'ineligible'),
				COUNT(*) FILTER (WHERE cl.status = 'eligible')
			FROM claim_lines cl
			WHERE cl.id IN (SELECT vcl.id FROM visible_claim_lines vcl WHERE vcl.case_id = cases.id)
		) l
		WHERE id = $1 AND id IN (SELECT id FROM visible_cases)`,
		caseID,
	).Scan, &d.Case, &sum.Total, &sum.NotYetResearched, &sum.Researching, &sum.Paused, &sum.Ineligible, &sum.Eligible)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query case: %w", err)
	}
	return &d, nil
}

func (s *store) CreateCase(ctx context.Context, title string, notes platform.NullString) (*Case, error) {
	return s.queryCase(ctx, "insert case",
		`INSERT INTO cases (title, notes) VALUES ($1, $2) RETURNING `+caseColumns, title, notes.SQLValue())
}

func (s *store) UpdateCase(ctx context.Context, caseID string, input UpdateCaseInput) (*Case, error) {
	return s.queryCase(ctx, "update case", `
		UPDATE cases
		SET
			title      = COALESCE($2, title),
			status     = COALESCE($3::case_status, status),
			notes      = CASE WHEN $4 THEN $5 ELSE notes END,
			pursued_root_person_id = CASE WHEN $6 THEN $7::uuid ELSE pursued_root_person_id END,
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND id IN (SELECT id FROM active_cases)
		RETURNING `+caseColumns,
		caseID, input.Title, input.Status, input.Notes.Set, input.Notes.SQLValue(),
		input.PursuedRootPersonID.Set, input.PursuedRootPersonID.SQLValue())
}

// SetArchived archives or unarchives a case that is not in the trash.
func (s *store) SetArchived(ctx context.Context, caseID string, archived bool) (*Case, error) {
	return s.queryCase(ctx, "set case archived", `
		UPDATE cases
		SET archived_at = CASE WHEN $2 THEN NOW() END, updated_at = NOW(), version = version + 1
		WHERE id = $1 AND id IN (SELECT id FROM visible_cases)
		RETURNING `+caseColumns, caseID, archived)
}

func (s *store) DeleteCase(ctx context.Context, caseID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE cases SET deleted_at = NOW(), version = version + 1 WHERE id = $1 AND deleted_at IS NULL`,
		caseID,
	)
	if err != nil {
		return fmt.Errorf("soft-delete case: %w", err)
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

func (s *store) RestoreCase(ctx context.Context, caseID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE cases SET deleted_at = NULL, version = version + 1 WHERE id = $1 AND deleted_at IS NOT NULL`, caseID)
	if err != nil {
		return fmt.Errorf("restore case: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

func (s *store) PermanentDeleteCase(ctx context.Context, caseID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`DELETE FROM cases WHERE id = $1 AND deleted_at IS NOT NULL`, caseID)
	if err != nil {
		return fmt.Errorf("permanent delete case: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

// errArchived refuses a write to an archived case, or to anything in one
// (domain model, rule 10).
var errArchived = platform.Conflict("This case is archived. Unarchive it to make changes.")

// RequireVisible returns ErrNotFound unless the case exists and is not in the
// trash. It is the check for reading, and takes no lock.
func (s *store) RequireVisible(ctx context.Context, caseID string) error {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT id::text FROM visible_cases WHERE id = $1`, caseID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("verify case is visible: %w", err)
	}
	return nil
}

// RequireActive returns ErrNotFound unless the case is visible, and a conflict
// if it is archived. It is the check for writing: it locks the case until the
// transaction ends, so the case cannot be archived or trashed while a write
// that depends on it is in progress.
func (s *store) RequireActive(ctx context.Context, caseID string) error {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT id::text FROM active_cases WHERE id = $1 FOR SHARE`, caseID,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.RequireVisible(ctx, caseID); err != nil {
			return err
		}
		return errArchived
	}
	if err != nil {
		return fmt.Errorf("verify case is active: %w", err)
	}
	return nil
}

// RequireNotArchived returns a conflict if the case is archived, and takes the
// lock Lock does. A trashed or missing case passes: it is for changes to
// records in the trash, which report those themselves.
func (s *store) RequireNotArchived(ctx context.Context, caseID string) error {
	var archived bool
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT archived_at IS NOT NULL FROM cases WHERE id = $1 FOR NO KEY UPDATE`, caseID,
	).Scan(&archived)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("verify case is not archived: %w", err)
	}
	if archived {
		return errArchived
	}
	return nil
}

// Lock takes an exclusive lock on a case about to be changed. Taking it before
// any check means simultaneous writes to the same case wait for each other
// instead of deadlocking.
func (s *store) Lock(ctx context.Context, caseID string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM cases WHERE id = $1 FOR NO KEY UPDATE`, caseID); err != nil {
		return fmt.Errorf("lock case: %w", err)
	}
	return nil
}

// HasVisibleLineTo reports whether a person is the root ancestor of a visible
// claim line in the case.
func (s *store) HasVisibleLineTo(ctx context.Context, caseID, personID string) (bool, error) {
	var has bool
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM visible_claim_lines WHERE case_id = $1 AND root_person_id = $2)`,
		caseID, personID).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("find claim lines to root ancestor: %w", err)
	}
	return has, nil
}

// LogName is the case's name for the activity log: its title. It reads trashed
// cases too, so restores and permanent deletes can be named.
func (s *store) LogName(ctx context.Context, caseID string) (string, error) {
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `SELECT title FROM cases WHERE id = $1`, caseID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("case log name: %w", err)
	}
	return name, nil
}

// Get returns a visible case, for the "before" side of an update's log entry.
func (s *store) Get(ctx context.Context, caseID string) (*Case, error) {
	return s.queryCase(ctx, "query case",
		`SELECT `+caseColumns+` FROM cases WHERE id = $1 AND id IN (SELECT id FROM visible_cases)`, caseID)
}
