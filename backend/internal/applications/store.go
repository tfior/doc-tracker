// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package applications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"github.com/tfior/doc-tracker/platform"
)

var ErrNotFound = fmt.Errorf("application %w", platform.ErrNotFound)

type Store interface {
	List(ctx context.Context, caseID string) ([]Application, error)
	LogName(ctx context.Context, caseID, id string) (string, error)
	AllInCase(ctx context.Context, caseID string, ids []string) (bool, error)
	People(ctx context.Context, caseID string) ([]person, error)
	Applicants(ctx context.Context, caseID string) (map[string][]string, error)
	PursuedLines(ctx context.Context, caseID string) (map[string]*PursuedLine, error)
	LatestSignOffs(ctx context.Context, caseID string) (map[string]*SignOff, error)
	HasCurrentSignOff(ctx context.Context, caseID string) (bool, error)

	Create(ctx context.Context, caseID string, input Input) (string, error)
	Update(ctx context.Context, id string, input Input) error
	Delete(ctx context.Context, id string) error
	SetApplicants(ctx context.Context, caseID, id string, personIDs []string) error
	RemoveApplicant(ctx context.Context, id, personID string) error
	CreateSignOff(ctx context.Context, id, userID, note string, b basis) error
	EndSignOff(ctx context.Context, id, signOffID, userID string, reasons []EndReason) (bool, error)
	SetBasis(ctx context.Context, signOffID string, b basis) error
}

type store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) Store {
	return &store{db: db}
}

// query runs a query and calls scan for each row.
func (s *store) query(ctx context.Context, what string, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("query %s: %w", what, err)
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return fmt.Errorf("scan %s: %w", what, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate %s: %w", what, err)
	}
	return nil
}

func (s *store) exec(ctx context.Context, what, query string, args ...any) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// List returns a case's applications as stored, oldest first.
func (s *store) List(ctx context.Context, caseID string) ([]Application, error) {
	items := []Application{}
	err := s.query(ctx, "applications", func(rows *sql.Rows) error {
		var a Application
		if err := rows.Scan(&a.ID, &a.CaseID, &a.Name, &a.VenueType, &a.Venue, &a.Notes, &a.Version, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return err
		}
		items = append(items, a)
		return nil
	}, `
		SELECT id::text, case_id::text, name, venue_type::text, venue, notes, version, created_at, updated_at
		FROM applications WHERE case_id = $1 ORDER BY created_at, id`, caseID)
	return items, err
}

func (s *store) LogName(ctx context.Context, caseID, id string) (string, error) {
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT name FROM applications WHERE id = $1 AND case_id = $2`, id, caseID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("log name: %w", err)
	}
	return name, nil
}

// AllInCase reports whether every ID is an application in the case.
func (s *store) AllInCase(ctx context.Context, caseID string, ids []string) (bool, error) {
	var all bool
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT NOT EXISTS (SELECT 1 FROM unnest($2::uuid[]) AS wanted(id)
		                   WHERE wanted.id NOT IN (SELECT id FROM applications WHERE case_id = $1))`,
		caseID, pq.Array(ids)).Scan(&all)
	if err != nil {
		return false, fmt.Errorf("find applications: %w", err)
	}
	return all, nil
}

// People returns everyone in a case, trashed people included, oldest first.
func (s *store) People(ctx context.Context, caseID string) ([]person, error) {
	var people []person
	err := s.query(ctx, "people", func(rows *sql.Rows) error {
		var p person
		if err := rows.Scan(&p.id, &p.name, &p.visible); err != nil {
			return err
		}
		people = append(people, p)
		return nil
	}, `
		SELECT p.id::text, p.first_name || ' ' || p.last_name, p.id IN (SELECT id FROM visible_people)
		FROM people p
		LEFT JOIN life_events birth ON birth.person_id = p.id
			AND birth.event_type = 'birth' AND birth.deleted_at IS NULL
		WHERE p.case_id = $1
		ORDER BY birth.event_date COLLATE "C" ASC NULLS LAST, p.created_at, p.id`, caseID)
	return people, err
}

// Applicants returns the applicants of each application in a case.
func (s *store) Applicants(ctx context.Context, caseID string) (map[string][]string, error) {
	out := map[string][]string{}
	err := s.query(ctx, "applicants", func(rows *sql.Rows) error {
		var id, personID string
		if err := rows.Scan(&id, &personID); err != nil {
			return err
		}
		out[id] = append(out[id], personID)
		return nil
	}, `SELECT application_id::text, person_id::text FROM application_applicants WHERE case_id = $1`, caseID)
	return out, err
}

// PursuedLines returns each applicant's visible claim line to the root ancestor
// the case pursues.
func (s *store) PursuedLines(ctx context.Context, caseID string) (map[string]*PursuedLine, error) {
	out := map[string]*PursuedLine{}
	err := s.query(ctx, "pursued claim lines", func(rows *sql.Rows) error {
		var applicantID string
		var l PursuedLine
		if err := rows.Scan(&applicantID, &l.ID, &l.Status, (*pq.StringArray)(&l.Path)); err != nil {
			return err
		}
		out[applicantID] = &l
		return nil
	}, `
		SELECT cl.applicant_person_id::text, cl.id::text, cl.status::text,
			ARRAY(SELECT m.person_id::text FROM claim_line_members m WHERE m.claim_line_id = cl.id ORDER BY m.position)
		FROM claim_lines cl
		JOIN cases c ON c.id = cl.case_id AND c.pursued_root_person_id = cl.root_person_id
		WHERE cl.id IN (SELECT id FROM visible_claim_lines WHERE case_id = $1)`, caseID)
	return out, err
}

// LatestSignOffs returns the current or last sign-off of each application in a case.
func (s *store) LatestSignOffs(ctx context.Context, caseID string) (map[string]*SignOff, error) {
	out := map[string]*SignOff{}
	err := s.query(ctx, "sign-offs", func(rows *sql.Rows) error {
		var id string
		var so SignOff
		var basisJSON, reasonsJSON []byte
		var endedByID, endedByName sql.NullString
		if err := rows.Scan(&id, &so.ID, &so.SignedOffBy.ID, &so.SignedOffBy.Name, &so.SignedOffAt, &so.Note, &basisJSON,
			&so.EndedAt, &endedByID, &endedByName, &reasonsJSON); err != nil {
			return err
		}
		if endedByID.Valid {
			so.EndedBy = &UserRef{ID: endedByID.String, Name: endedByName.String}
		}
		so.EndReasons = []EndReason{}
		if reasonsJSON != nil {
			if err := json.Unmarshal(reasonsJSON, &so.EndReasons); err != nil {
				return err
			}
		}
		out[id] = &so
		return json.Unmarshal(basisJSON, &so.basis)
	}, `
		SELECT DISTINCT ON (so.application_id)
			so.application_id::text, so.id::text, u.id::text, u.first_name || ' ' || u.last_name, so.signed_off_at,
			so.note, so.basis, so.ended_at, e.id::text, e.first_name || ' ' || e.last_name, so.end_reasons
		FROM application_sign_offs so
		JOIN applications a ON a.id = so.application_id
		JOIN users u ON u.id = so.signed_off_by
		LEFT JOIN users e ON e.id = so.ended_by
		WHERE a.case_id = $1
		ORDER BY so.application_id, so.ended_at IS NULL DESC, so.signed_off_at DESC`, caseID)
	return out, err
}

func (s *store) HasCurrentSignOff(ctx context.Context, caseID string) (bool, error) {
	var has bool
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM application_sign_offs so JOIN applications a ON a.id = so.application_id
		               WHERE a.case_id = $1 AND so.ended_at IS NULL)`, caseID).Scan(&has)
	if err != nil {
		return false, fmt.Errorf("find current sign-offs: %w", err)
	}
	return has, nil
}

// Create saves an application without its applicants.
func (s *store) Create(ctx context.Context, caseID string, input Input) (string, error) {
	var id string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		INSERT INTO applications (case_id, name, venue_type, venue, notes)
		VALUES ($1, $2, $3::venue_type, $4, $5) RETURNING id::text`,
		caseID, input.Name, input.VenueType, input.Venue.SQLValue(), input.Notes.SQLValue()).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert application: %w", err)
	}
	return id, nil
}

func (s *store) Update(ctx context.Context, id string, input Input) error {
	return s.exec(ctx, "update application", `
		UPDATE applications SET
			name       = COALESCE($2, name),
			venue_type = COALESCE($3::venue_type, venue_type),
			venue      = CASE WHEN $4 THEN $5 ELSE venue END,
			notes      = CASE WHEN $6 THEN $7 ELSE notes END,
			updated_at = NOW(), version = version + 1
		WHERE id = $1`,
		id, input.Name, input.VenueType, input.Venue.Set, input.Venue.SQLValue(), input.Notes.Set, input.Notes.SQLValue())
}

func (s *store) Delete(ctx context.Context, id string) error {
	return s.exec(ctx, "delete application", `DELETE FROM applications WHERE id = $1`, id)
}

// SetApplicants replaces an application's applicants.
func (s *store) SetApplicants(ctx context.Context, caseID, id string, personIDs []string) error {
	if err := s.exec(ctx, "clear applicants", `DELETE FROM application_applicants WHERE application_id = $1`, id); err != nil {
		return err
	}
	return s.exec(ctx, "insert applicants", `
		INSERT INTO application_applicants (application_id, person_id, case_id)
		SELECT $1, person_id, $3 FROM unnest($2::uuid[]) AS person_id`, id, pq.Array(personIDs), caseID)
}

func (s *store) RemoveApplicant(ctx context.Context, id, personID string) error {
	if err := s.exec(ctx, "remove applicant",
		`DELETE FROM application_applicants WHERE application_id = $1 AND person_id = $2`, id, personID); err != nil {
		return err
	}
	return s.bump(ctx, id)
}

// bump records a change to an application kept outside its own row.
func (s *store) bump(ctx context.Context, id string) error {
	return s.exec(ctx, "raise application version",
		`UPDATE applications SET updated_at = NOW(), version = version + 1 WHERE id = $1`, id)
}

func (s *store) CreateSignOff(ctx context.Context, id, userID, note string, b basis) error {
	basisJSON, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("marshal sign-off basis: %w", err)
	}
	if err := s.exec(ctx, "insert sign-off", `
		INSERT INTO application_sign_offs (application_id, signed_off_by, note, basis)
		VALUES ($1, $2, NULLIF($3, ''), $4::jsonb)`, id, userID, note, string(basisJSON)); err != nil {
		return err
	}
	return s.bump(ctx, id)
}

// EndSignOff ends a sign-off, and reports false if something else already had.
func (s *store) EndSignOff(ctx context.Context, id, signOffID, userID string, reasons []EndReason) (bool, error) {
	reasonsJSON, err := json.Marshal(reasons)
	if err != nil {
		return false, fmt.Errorf("marshal end reasons: %w", err)
	}
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE application_sign_offs SET ended_at = NOW(), ended_by = $2, end_reasons = $3::jsonb
		WHERE id = $1 AND ended_at IS NULL`, signOffID, userID, string(reasonsJSON))
	if err != nil {
		return false, fmt.Errorf("end sign-off: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return false, nil
	}
	return true, s.bump(ctx, id)
}

func (s *store) SetBasis(ctx context.Context, signOffID string, b basis) error {
	basisJSON, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("marshal sign-off basis: %w", err)
	}
	return s.exec(ctx, "update sign-off basis",
		`UPDATE application_sign_offs SET basis = $2::jsonb WHERE id = $1 AND ended_at IS NULL`, signOffID, string(basisJSON))
}
