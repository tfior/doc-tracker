// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package documents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
	"github.com/tfior/doc-tracker/platform"
)

var ErrNotFound = fmt.Errorf("document %w", platform.ErrNotFound)

var validPhases = map[string]bool{
	"official_copy": true, "amendment": true, "apostille": true, "translation": true,
}

type Store interface {
	StatusPhase(ctx context.Context, statusID string) (string, error)
	IDsForLifeEvent(ctx context.Context, caseID, eventID string) ([]string, error)
	IDsForPerson(ctx context.Context, caseID, personID string) ([]string, error)
	Get(ctx context.Context, caseID, id string) (*Document, error)
	LogName(ctx context.Context, caseID, id string) (string, error)
	LockVisible(ctx context.Context, caseID, id string) (personID string, err error)
	ListDocuments(ctx context.Context, caseID string) ([]Document, error)
	ListDocumentStatuses(ctx context.Context, phase string) ([]DocumentStatus, error)
	CreateDocument(ctx context.Context, caseID, personID, docType, title string, input UpdateDocumentInput, checkedBy string) (*Document, error)
	UpdateDocument(ctx context.Context, caseID, docID string, input UpdateDocumentInput, check checkChange, userID string) (*Document, error)
	DeleteDocument(ctx context.Context, caseID, docID string) error
	RequireVisible(ctx context.Context, caseID, docID string) (personID string, err error)
	TrashedParents(ctx context.Context, caseID, docID string) (personID string, lifeEventID *string, err error)
	MoveEventDocuments(ctx context.Context, caseID, eventID, personID string) ([]MovedDocument, error)
	LockEventDocuments(ctx context.Context, caseID, eventID string) error
	Restore(ctx context.Context, caseID, id string) error
	PermanentDelete(ctx context.Context, caseID, id string) error
	PacketStates(ctx context.Context, caseIDs []string) (map[string][]packetState, error)
	PacketDocuments(ctx context.Context, caseID string) ([]PacketDocument, error)
	SetLimit(ctx context.Context, caseID, docID string, applicationIDs []string) error
	RemoveApplication(ctx context.Context, caseID, applicationID string) ([]LimitChange, error)
	Recorded(ctx context.Context, docID string) (Recorded, error)
	SaveRecorded(ctx context.Context, docID string, recorded map[string]*IndividualDetails) error
}

type store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) Store {
	return &store{db: db}
}

// selectRecorded reads one document's recorded individuals as JSON.
const selectRecorded = `
	SELECT json_object_agg(r.role, json_build_object(
			'name', r.name, 'birth_date', r.birth_date, 'age', r.age, 'birth_place', r.birth_place))
		 FROM recorded_individuals r WHERE r.document_id = $1`

// selectDocuments reads documents in the order scanDocument expects, with each
// phase's status and the name of the user who checked the details.
const selectDocuments = `
	SELECT
		d.id::text, d.case_id::text, d.person_id::text, d.life_event_id::text,
		d.document_type::text, d.title,
		d.issuing_authority, d.issue_date,
		d.registration_date, d.recorded_event_date, d.recorded_marriage_date,
		(SELECT json_object_agg(r.role, json_build_object(
			'name', r.name, 'birth_date', r.birth_date, 'age', r.age, 'birth_place', r.birth_place))
		 FROM recorded_individuals r WHERE r.document_id = d.id),
		CASE WHEN le.event_date_qualifier = 'exact' THEN le.event_date ELSE '' END, le.spouse_person_id IS NOT NULL,
		d.details_checked, d.details_checked_at, u.id::text, u.first_name || ' ' || u.last_name,
		d.for_submission, d.notes,
		oc.id::text, oc.label, oc.phase::text, oc.progress_bucket::text, oc.system_key, d.official_copy_status_since, d.official_copy_reference,
		am.id::text, am.label, am.phase::text, am.progress_bucket::text, d.amendment_status_since, d.amendment_reference,
		ap.id::text, ap.label, ap.phase::text, ap.progress_bucket::text, d.apostille_status_since, d.apostille_reference,
		tr.id::text, tr.label, tr.phase::text, tr.progress_bucket::text, d.translation_status_since, d.translation_reference,
		ARRAY(SELECT da.application_id::text FROM document_applications da WHERE da.document_id = d.id ORDER BY da.application_id),
		d.version, d.created_at, d.updated_at
	FROM documents d
	JOIN document_statuses oc ON oc.id = d.official_copy_status_id
	JOIN document_statuses am ON am.id = d.amendment_status_id
	JOIN document_statuses ap ON ap.id = d.apostille_status_id
	JOIN document_statuses tr ON tr.id = d.translation_status_id
	LEFT JOIN users u ON u.id = d.details_checked_by
	LEFT JOIN life_events le ON le.id = d.life_event_id`

func (s *store) ListDocuments(ctx context.Context, caseID string) ([]Document, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, selectDocuments+`
		WHERE d.id IN (SELECT id FROM visible_documents WHERE case_id = $1)
		ORDER BY d.created_at ASC, d.id ASC`,
		caseID)
	if err != nil {
		return nil, fmt.Errorf("query documents: %w", err)
	}
	defer rows.Close()

	items := []Document{}
	for rows.Next() {
		d, err := scanDocument(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("scan document: %w", err)
		}
		items = append(items, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate documents: %w", err)
	}

	return items, nil
}

func (s *store) ListDocumentStatuses(ctx context.Context, phase string) ([]DocumentStatus, error) {
	var rows *sql.Rows
	var err error

	if phase == "" {
		rows, err = platform.Conn(ctx, s.db).QueryContext(ctx, `
			SELECT id::text, label, phase::text, is_system, progress_bucket::text
			FROM document_statuses
			ORDER BY phase, progress_bucket, label`)
	} else {
		rows, err = platform.Conn(ctx, s.db).QueryContext(ctx, `
			SELECT id::text, label, phase::text, is_system, progress_bucket::text
			FROM document_statuses
			WHERE phase = $1 OR phase = 'any'
			ORDER BY progress_bucket, label`,
			phase)
	}
	if err != nil {
		return nil, fmt.Errorf("query document statuses: %w", err)
	}
	defer rows.Close()

	items := []DocumentStatus{}
	for rows.Next() {
		var ds DocumentStatus
		if err := rows.Scan(&ds.ID, &ds.Label, &ds.Phase, &ds.IsSystem, &ds.ProgressBucket); err != nil {
			return nil, fmt.Errorf("scan document status: %w", err)
		}
		items = append(items, ds)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate document statuses: %w", err)
	}

	return items, nil
}

// CreateDocument inserts a document. A non-empty checkedBy records a details
// check by that user, now.
func (s *store) CreateDocument(ctx context.Context, caseID, personID, docType, title string, input UpdateDocumentInput, checkedBy string) (*Document, error) {

	defaults, err := s.phaseDefaults(ctx)
	if err != nil {
		return nil, err
	}

	var lifeEventID sql.NullString
	if input.LifeEventID.Set && input.LifeEventID.Valid {
		lifeEventID = sql.NullString{String: input.LifeEventID.Value, Valid: true}
	}

	var docID string
	err = platform.Conn(ctx, s.db).QueryRowContext(ctx, `
		INSERT INTO documents
			(case_id, person_id, life_event_id,
			 official_copy_status_id, amendment_status_id, apostille_status_id, translation_status_id,
			 document_type, title,
			 issuing_authority, issue_date,
			 registration_date, recorded_event_date, recorded_marriage_date, notes,
			 for_submission, details_checked, details_checked_at, details_checked_by)
		VALUES ($1, $2, $3::uuid,
			$4, $5, $6, $7,
			$8::document_type, $9,
			$10, $11,
			$12, $13, $14,
			$15,
			COALESCE($16::boolean, TRUE), $17 <> '',
			CASE WHEN $17 <> '' THEN NOW() END, NULLIF($17, '')::uuid)
		RETURNING id::text`,
		caseID, personID, lifeEventID,
		defaults["official_copy"], defaults["amendment"], defaults["apostille"], defaults["translation"],
		docType, title,
		nullToSQL(input.IssuingAuthority),
		nullToSQL(input.IssueDate),
		nullToSQL(input.RegistrationDate),
		nullToSQL(input.RecordedEventDate),
		nullToSQL(input.RecordedMarriageDate),
		nullToSQL(input.Notes),
		input.ForSubmission, checkedBy,
	).Scan(&docID)
	if err != nil {
		return nil, fmt.Errorf("insert document: %w", err)
	}
	if err := s.SaveRecorded(ctx, docID, input.Recorded); err != nil {
		return nil, err
	}

	return s.getDocument(ctx, caseID, docID)
}

// UpdateDocument saves the fields input sets, and does check to the details
// check; a new check is recorded against userID. A phase whose status changes
// is dated now, unless the input dates it.
func (s *store) UpdateDocument(ctx context.Context, caseID, docID string, input UpdateDocumentInput, check checkChange, userID string) (*Document, error) {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE documents SET
			title                = COALESCE($3, title),
			document_type        = COALESCE($4::document_type, document_type),
			issuing_authority    = CASE WHEN $5  THEN $6         ELSE issuing_authority    END,
			issue_date           = CASE WHEN $7  THEN $8         ELSE issue_date           END,
			registration_date    = CASE WHEN $9  THEN $10        ELSE registration_date    END,
			recorded_event_date    = CASE WHEN $11 THEN $12      ELSE recorded_event_date    END,
			recorded_marriage_date = CASE WHEN $13 THEN $14      ELSE recorded_marriage_date END,
			notes                = CASE WHEN $15 THEN $16        ELSE notes                END,
			details_checked      = CASE $17::int WHEN 1 THEN TRUE WHEN 2 THEN FALSE ELSE details_checked END,
			details_checked_at   = CASE $17::int WHEN 1 THEN NOW() WHEN 2 THEN NULL ELSE details_checked_at END,
			details_checked_by   = CASE $17::int WHEN 1 THEN $18::uuid WHEN 2 THEN NULL ELSE details_checked_by END,
			person_id            = COALESCE($19::uuid, person_id),
			life_event_id        = CASE WHEN $20 THEN $21::uuid  ELSE life_event_id        END,
			official_copy_status_id = COALESCE($22::uuid, official_copy_status_id),
			amendment_status_id     = COALESCE($23::uuid, amendment_status_id),
			apostille_status_id     = COALESCE($24::uuid, apostille_status_id),
			translation_status_id   = COALESCE($25::uuid, translation_status_id),
			official_copy_status_since = CASE WHEN $26::timestamptz IS NOT NULL THEN $26
				WHEN $22::uuid <> official_copy_status_id THEN NOW() ELSE official_copy_status_since END,
			amendment_status_since     = CASE WHEN $27::timestamptz IS NOT NULL THEN $27
				WHEN $23::uuid <> amendment_status_id     THEN NOW() ELSE amendment_status_since END,
			apostille_status_since     = CASE WHEN $28::timestamptz IS NOT NULL THEN $28
				WHEN $24::uuid <> apostille_status_id     THEN NOW() ELSE apostille_status_since END,
			translation_status_since   = CASE WHEN $29::timestamptz IS NOT NULL THEN $29
				WHEN $25::uuid <> translation_status_id   THEN NOW() ELSE translation_status_since END,
			official_copy_reference = CASE WHEN $30 THEN $31 ELSE official_copy_reference END,
			amendment_reference     = CASE WHEN $32 THEN $33 ELSE amendment_reference     END,
			apostille_reference     = CASE WHEN $34 THEN $35 ELSE apostille_reference     END,
			translation_reference   = CASE WHEN $36 THEN $37 ELSE translation_reference   END,
			for_submission          = COALESCE($38::boolean, for_submission),
			updated_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		docID, caseID,
		input.Title,
		input.DocumentType,
		input.IssuingAuthority.Set, nullToSQL(input.IssuingAuthority),
		input.IssueDate.Set, nullToSQL(input.IssueDate),
		input.RegistrationDate.Set, nullToSQL(input.RegistrationDate),
		input.RecordedEventDate.Set, nullToSQL(input.RecordedEventDate),
		input.RecordedMarriageDate.Set, nullToSQL(input.RecordedMarriageDate),
		input.Notes.Set, nullToSQL(input.Notes),
		int(check), sql.NullString{String: userID, Valid: check == checkSet},
		input.PersonID,
		input.LifeEventID.Set, nullToSQL(input.LifeEventID),
		input.OfficialCopy.StatusID, input.Amendment.StatusID, input.Apostille.StatusID, input.Translation.StatusID,
		input.OfficialCopy.Since, input.Amendment.Since, input.Apostille.Since, input.Translation.Since,
		input.OfficialCopy.Reference.Set, nullToSQL(input.OfficialCopy.Reference),
		input.Amendment.Reference.Set, nullToSQL(input.Amendment.Reference),
		input.Apostille.Reference.Set, nullToSQL(input.Apostille.Reference),
		input.Translation.Reference.Set, nullToSQL(input.Translation.Reference),
		input.ForSubmission,
	)
	if err != nil {
		return nil, fmt.Errorf("update document: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	if err := s.SaveRecorded(ctx, docID, input.Recorded); err != nil {
		return nil, err
	}

	return s.getDocument(ctx, caseID, docID)
}

// SaveRecorded replaces what a document records about each individual given;
// nil clears one, and a role left out is left alone.
func (s *store) SaveRecorded(ctx context.Context, docID string, recorded map[string]*IndividualDetails) error {
	conn := platform.Conn(ctx, s.db)
	for role, d := range recorded {
		if _, err := conn.ExecContext(ctx,
			`DELETE FROM recorded_individuals WHERE document_id = $1 AND role = $2::recorded_role`, docID, role); err != nil {
			return fmt.Errorf("clear recorded %s: %w", role, err)
		}
		if d == nil {
			continue
		}
		if _, err := conn.ExecContext(ctx, `
			INSERT INTO recorded_individuals (document_id, role, name, birth_date, age, birth_place)
			VALUES ($1, $2::recorded_role, $3, $4, $5, $6)`,
			docID, role, d.Name, d.BirthDate, d.Age, d.BirthPlace); err != nil {
			return fmt.Errorf("save recorded %s: %w", role, err)
		}
	}
	return nil
}

// Recorded returns what a document records about each individual, whether or
// not the document is in the trash.
func (s *store) Recorded(ctx context.Context, docID string) (Recorded, error) {
	var raw []byte
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx, selectRecorded, docID).Scan(&raw)
	if err != nil {
		return nil, fmt.Errorf("get recorded individuals: %w", err)
	}
	return parseRecorded(raw)
}

// parseRecorded reads individuals from the JSON the queries build.
func parseRecorded(raw []byte) (Recorded, error) {
	r := Recorded{}
	for _, role := range recordedRoles {
		r[role] = nil
	}
	if raw == nil {
		return r, nil
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("read recorded individuals: %w", err)
	}
	return r, nil
}

func (s *store) DeleteDocument(ctx context.Context, caseID, docID string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx, `
		UPDATE documents SET deleted_at = NOW(), version = version + 1
		WHERE id = $1 AND case_id = $2 AND deleted_at IS NULL`,
		docID, caseID,
	)
	if err != nil {
		return fmt.Errorf("soft-delete document: %w", err)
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

func (s *store) getDocument(ctx context.Context, caseID, docID string) (*Document, error) {
	row := platform.Conn(ctx, s.db).QueryRowContext(ctx, selectDocuments+`
		WHERE d.id = $1 AND d.case_id = $2 AND d.deleted_at IS NULL`,
		docID, caseID,
	)
	d, err := scanDocument(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get document: %w", err)
	}
	return d, nil
}

// phaseDefaults returns a map of phase → default status UUID for document creation.
func (s *store) phaseDefaults(ctx context.Context) (map[string]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT phase::text, id::text FROM document_statuses WHERE system_key IN
		 ('official_copy_default', 'amendment_default', 'apostille_default', 'translation_default')`)
	if err != nil {
		return nil, fmt.Errorf("get phase defaults: %w", err)
	}
	defer rows.Close()

	defaults := make(map[string]string, 4)
	for rows.Next() {
		var phase, id string
		if err := rows.Scan(&phase, &id); err != nil {
			return nil, fmt.Errorf("scan phase default: %w", err)
		}
		defaults[phase] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate phase defaults: %w", err)
	}
	if len(defaults) != 4 {
		return nil, fmt.Errorf("expected 4 phase defaults, got %d", len(defaults))
	}
	return defaults, nil
}

func scanDocument(scan func(...any) error) (*Document, error) {
	var d Document
	var lifeEventID, issuingAuthority, issueDate sql.NullString
	var registrationDate, recordedEventDate, recordedMarriageDate, notes sql.NullString
	var recorded []byte
	var checkedAt sql.NullTime
	var checkedByID, checkedByName sql.NullString
	var ocRef, amRef, apRef, trRef sql.NullString
	var ocKey sql.NullString

	if err := scan(
		&d.ID, &d.CaseID, &d.PersonID, &lifeEventID,
		&d.DocumentType, &d.Title,
		&issuingAuthority, &issueDate,
		&registrationDate, &recordedEventDate, &recordedMarriageDate,
		&recorded, &d.exactEventDate, &d.sharedMarriage,
		&d.DetailsChecked, &checkedAt, &checkedByID, &checkedByName,
		&d.ForSubmission, &notes,
		&d.OfficialCopyStatus.ID, &d.OfficialCopyStatus.Label, &d.OfficialCopyStatus.Phase, &d.OfficialCopyStatus.ProgressBucket, &ocKey,
		&d.OfficialCopyStatusSince, &ocRef,
		&d.AmendmentStatus.ID, &d.AmendmentStatus.Label, &d.AmendmentStatus.Phase, &d.AmendmentStatus.ProgressBucket,
		&d.AmendmentStatusSince, &amRef,
		&d.ApostilleStatus.ID, &d.ApostilleStatus.Label, &d.ApostilleStatus.Phase, &d.ApostilleStatus.ProgressBucket,
		&d.ApostilleStatusSince, &apRef,
		&d.TranslationStatus.ID, &d.TranslationStatus.Label, &d.TranslationStatus.Phase, &d.TranslationStatus.ProgressBucket,
		&d.TranslationStatusSince, &trRef,
		(*pq.StringArray)(&d.LimitedToApplicationIDs),
		&d.Version, &d.CreatedAt, &d.UpdatedAt,
	); err != nil {
		return nil, err
	}

	setString(&d.LifeEventID, lifeEventID)
	setString(&d.IssuingAuthority, issuingAuthority)
	setString(&d.IssueDate, issueDate)
	setString(&d.RegistrationDate, registrationDate)
	setString(&d.RecordedEventDate, recordedEventDate)
	setString(&d.RecordedMarriageDate, recordedMarriageDate)
	var err error
	if d.Recorded, err = parseRecorded(recorded); err != nil {
		return nil, err
	}
	d.fillBirthDate()
	setString(&d.Notes, notes)
	setString(&d.OfficialCopyReference, ocRef)
	setString(&d.AmendmentReference, amRef)
	setString(&d.ApostilleReference, apRef)
	setString(&d.TranslationReference, trRef)
	if checkedAt.Valid {
		t := checkedAt.Time.UTC()
		d.DetailsCheckedAt = &t
	}
	if checkedByID.Valid {
		d.DetailsCheckedBy = &UserRef{ID: checkedByID.String, Name: checkedByName.String}
	}
	for _, t := range []*time.Time{&d.OfficialCopyStatusSince, &d.AmendmentStatusSince, &d.ApostilleStatusSince, &d.TranslationStatusSince} {
		*t = t.UTC()
	}
	d.officialCopyKey = ocKey.String

	return &d, nil
}

func nullToSQL(f platform.NullString) sql.NullString {
	return sql.NullString{String: f.Value, Valid: f.Valid}
}

func setString(dest **string, ns sql.NullString) {
	if ns.Valid {
		s := ns.String
		*dest = &s
	}
}

func (s *store) Restore(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`UPDATE documents SET deleted_at = NULL, version = version + 1 WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("restore document: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

func (s *store) PermanentDelete(ctx context.Context, caseID, id string) error {
	result, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`DELETE FROM documents WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		id, caseID)
	if err != nil {
		return fmt.Errorf("permanent delete document: %w", err)
	}
	return platform.RequireOneRow(result, ErrNotFound)
}

// RequireVisible returns the document's person, or ErrNotFound unless the
// document is visible: not in the trash, in a visible case, and beneath a
// visible life event, or a visible person when it has none. It locks the
// document, its person, its life event and its case until the transaction ends.
func (s *store) RequireVisible(ctx context.Context, caseID, docID string) (string, error) {
	conn := platform.Conn(ctx, s.db)
	var personID string
	var lifeEventID sql.NullString
	err := conn.QueryRowContext(ctx,
		`SELECT person_id::text, life_event_id::text FROM visible_documents
		 WHERE id = $1 AND case_id = $2 FOR SHARE`,
		docID, caseID,
	).Scan(&personID, &lifeEventID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("verify document: %w", err)
	}
	// The view checks the people and life event it depends on without locking
	// them, so lock them here, people first: none can then be trashed while
	// this document is being changed. A document under a life event depends on
	// the event's people, both spouses for a shared marriage.
	if _, err := conn.ExecContext(ctx, `
		SELECT p.id FROM people p
		WHERE p.id = $1 OR p.id IN (SELECT le.person_id FROM life_events le WHERE le.id = $2
		                            UNION SELECT le.spouse_person_id FROM life_events le WHERE le.id = $2)
		ORDER BY p.id FOR SHARE`, personID, lifeEventID); err != nil {
		return "", fmt.Errorf("lock document's people: %w", err)
	}
	if lifeEventID.Valid {
		var id string
		err := conn.QueryRowContext(ctx,
			`SELECT id::text FROM life_events WHERE id = $1 AND deleted_at IS NULL FOR SHARE`,
			lifeEventID.String,
		).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", fmt.Errorf("verify document's life event: %w", err)
		}
	}
	return personID, nil
}

// TrashedParents returns the person and life event of a document that is in
// the trash, or ErrNotFound if the document is not in the trash.
func (s *store) TrashedParents(ctx context.Context, caseID, docID string) (string, *string, error) {
	var personID string
	var lifeEventID sql.NullString
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT person_id::text, life_event_id::text FROM documents
		 WHERE id = $1 AND case_id = $2 AND deleted_at IS NOT NULL`,
		docID, caseID,
	).Scan(&personID, &lifeEventID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, fmt.Errorf("get trashed document: %w", err)
	}
	var ev *string
	setString(&ev, lifeEventID)
	return personID, ev, nil
}

// MoveEventDocuments gives every document under a life event, including any in
// the trash, the event's new person.
func (s *store) MoveEventDocuments(ctx context.Context, caseID, eventID, personID string) ([]MovedDocument, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		UPDATE documents d SET person_id = $3, updated_at = NOW(), version = version + 1
		FROM (SELECT id, person_id FROM documents
		      WHERE life_event_id = $1 AND case_id = $2 AND person_id <> $3) old
		WHERE d.id = old.id
		RETURNING d.id::text, d.title, old.person_id::text`,
		eventID, caseID, personID,
	)
	if err != nil {
		return nil, fmt.Errorf("move event documents: %w", err)
	}
	defer rows.Close()
	moved := []MovedDocument{}
	for rows.Next() {
		var m MovedDocument
		if err := rows.Scan(&m.ID, &m.Title, &m.FromPersonID); err != nil {
			return nil, fmt.Errorf("scan moved document: %w", err)
		}
		moved = append(moved, m)
	}
	return moved, rows.Err()
}

// LockVisible takes an exclusive lock on a row about to be changed, then checks
// that it is visible. Taking the exclusive lock first means simultaneous writes
// to the same row wait for each other instead of deadlocking.
func (s *store) LockVisible(ctx context.Context, caseID, id string) (string, error) {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM documents WHERE id = $1 FOR NO KEY UPDATE`, id); err != nil {
		return "", fmt.Errorf("lock documents: %w", err)
	}
	return s.RequireVisible(ctx, caseID, id)
}

// LockEventDocuments takes an exclusive lock on every document under a life
// event. Anything that changes both an event and its documents locks the
// documents first, the same order a document write uses, so the two cannot
// deadlock.
func (s *store) LockEventDocuments(ctx context.Context, caseID, eventID string) error {
	if _, err := platform.Conn(ctx, s.db).ExecContext(ctx,
		`SELECT id FROM documents WHERE life_event_id = $1 AND case_id = $2 ORDER BY id FOR NO KEY UPDATE`,
		eventID, caseID); err != nil {
		return fmt.Errorf("lock event documents: %w", err)
	}
	return nil
}

// Get returns a visible record, for the "before" side of an update's log entry.
func (s *store) Get(ctx context.Context, caseID, id string) (*Document, error) {
	return s.getDocument(ctx, caseID, id)
}

// LogName is the record's name for the activity log. It reads trashed records
// too, so restores and permanent deletes can be named.
func (s *store) LogName(ctx context.Context, caseID, id string) (string, error) {
	var name string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT title FROM documents WHERE id = $1 AND case_id = $2`, id, caseID,
	).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("log name: %w", err)
	}
	return name, nil
}

// IDsForPerson returns the IDs of a person's documents, trashed ones included.
func (s *store) IDsForPerson(ctx context.Context, caseID, personID string) ([]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT id::text FROM documents WHERE case_id = $1 AND person_id = $2 ORDER BY id`, caseID, personID)
	if err != nil {
		return nil, fmt.Errorf("IDsForPerson: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("IDsForPerson: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// IDsForLifeEvent returns the IDs of a life event's documents, trashed ones included.
func (s *store) IDsForLifeEvent(ctx context.Context, caseID, eventID string) ([]string, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx,
		`SELECT id::text FROM documents WHERE case_id = $1 AND life_event_id = $2 ORDER BY id`, caseID, eventID)
	if err != nil {
		return nil, fmt.Errorf("IDsForLifeEvent: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("IDsForLifeEvent: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// StatusPhase returns the phase a status belongs to ("any" for statuses offered
// in every phase), or ErrNotFound if there is no such status.
func (s *store) StatusPhase(ctx context.Context, statusID string) (string, error) {
	var phase string
	err := platform.Conn(ctx, s.db).QueryRowContext(ctx,
		`SELECT phase::text FROM document_statuses WHERE id = $1`, statusID,
	).Scan(&phase)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("status phase: %w", err)
	}
	return phase, nil
}

// PacketStates reads, for each case asked about, what readiness needs to know
// about each of its visible Documents.
func (s *store) PacketStates(ctx context.Context, caseIDs []string) (map[string][]packetState, error) {
	out := map[string][]packetState{}
	if len(caseIDs) == 0 {
		return out, nil
	}
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		SELECT d.case_id::text, oc.system_key, d.for_submission, d.details_checked,
			oc.progress_bucket::text, am.progress_bucket::text, ap.progress_bucket::text, tr.progress_bucket::text
		FROM documents d
		JOIN visible_documents a ON a.id = d.id
		JOIN document_statuses oc ON oc.id = d.official_copy_status_id
		JOIN document_statuses am ON am.id = d.amendment_status_id
		JOIN document_statuses ap ON ap.id = d.apostille_status_id
		JOIN document_statuses tr ON tr.id = d.translation_status_id
		WHERE d.case_id = ANY($1::uuid[])`,
		pq.Array(caseIDs))
	if err != nil {
		return nil, fmt.Errorf("query packet states: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var caseID string
		var ocKey sql.NullString
		var forSubmission, checked bool
		var buckets [4]string
		if err := rows.Scan(&caseID, &ocKey, &forSubmission, &checked,
			&buckets[0], &buckets[1], &buckets[2], &buckets[3]); err != nil {
			return nil, fmt.Errorf("scan packet state: %w", err)
		}
		out[caseID] = append(out[caseID], packetStateOf(ocKey.String, forSubmission, checked, buckets))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate packet states: %w", err)
	}
	return out, nil
}

// PacketDocuments returns a case's visible Documents in the packet, oldest
// record first.
func (s *store) PacketDocuments(ctx context.Context, caseID string) ([]PacketDocument, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		SELECT d.id::text, d.title, d.person_id::text, COALESCE(le.spouse_person_id::text, ''), COALESCE(le.event_date, ''),
			ARRAY(SELECT da.application_id::text FROM document_applications da WHERE da.document_id = d.id),
			COALESCE(oc.system_key, ''), d.for_submission, d.details_checked,
			oc.progress_bucket::text, am.progress_bucket::text, ap.progress_bucket::text, tr.progress_bucket::text
		FROM documents d
		JOIN visible_documents v ON v.id = d.id
		LEFT JOIN life_events le ON le.id = d.life_event_id
		JOIN document_statuses oc ON oc.id = d.official_copy_status_id
		JOIN document_statuses am ON am.id = d.amendment_status_id
		JOIN document_statuses ap ON ap.id = d.apostille_status_id
		JOIN document_statuses tr ON tr.id = d.translation_status_id
		WHERE d.case_id = $1
		ORDER BY d.created_at, d.id`, caseID)
	if err != nil {
		return nil, fmt.Errorf("query packet documents: %w", err)
	}
	defer rows.Close()

	docs := []PacketDocument{}
	for rows.Next() {
		var d PacketDocument
		var ocKey string
		var forSubmission, checked bool
		var buckets [4]string
		if err := rows.Scan(&d.ID, &d.Title, &d.PersonID, &d.SpouseID, &d.EventDate, (*pq.StringArray)(&d.LimitedTo),
			&ocKey, &forSubmission, &checked, &buckets[0], &buckets[1], &buckets[2], &buckets[3]); err != nil {
			return nil, fmt.Errorf("scan packet document: %w", err)
		}
		if status, ok := statusOf(packetStateOf(ocKey, forSubmission, checked, buckets)); ok {
			d.Ready = status == ReadinessReady
			docs = append(docs, d)
		}
	}
	return docs, rows.Err()
}

// SetLimit replaces the applications a document is limited to.
func (s *store) SetLimit(ctx context.Context, caseID, docID string, applicationIDs []string) error {
	conn := platform.Conn(ctx, s.db)
	if _, err := conn.ExecContext(ctx, `DELETE FROM document_applications WHERE document_id = $1`, docID); err != nil {
		return fmt.Errorf("clear document limit: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO document_applications (document_id, application_id, case_id)
		SELECT DISTINCT $1::uuid, application_id, $3::uuid FROM unnest($2::uuid[]) AS application_id`,
		docID, pq.Array(applicationIDs), caseID); err != nil {
		return fmt.Errorf("set document limit: %w", err)
	}
	return nil
}

// RemoveApplication removes an application from the limit of every document,
// trashed ones included, and returns the documents it changed.
func (s *store) RemoveApplication(ctx context.Context, caseID, applicationID string) ([]LimitChange, error) {
	rows, err := platform.Conn(ctx, s.db).QueryContext(ctx, `
		WITH removed AS (
			DELETE FROM document_applications WHERE case_id = $1 AND application_id = $2 RETURNING document_id
		)
		UPDATE documents d SET updated_at = NOW(), version = version + 1
		FROM removed WHERE d.id = removed.document_id
		RETURNING d.id::text, d.title,
			ARRAY(SELECT da.application_id::text FROM document_applications da WHERE da.document_id = d.id ORDER BY da.application_id),
			ARRAY(SELECT da.application_id::text FROM document_applications da
			      WHERE da.document_id = d.id AND da.application_id <> $2 ORDER BY da.application_id)`,
		caseID, applicationID)
	if err != nil {
		return nil, fmt.Errorf("remove application from document limits: %w", err)
	}
	defer rows.Close()
	var changed []LimitChange
	for rows.Next() {
		var c LimitChange
		// The statement still sees the rows it deletes, so From includes them.
		if err := rows.Scan(&c.ID, &c.Title, (*pq.StringArray)(&c.From), (*pq.StringArray)(&c.To)); err != nil {
			return nil, fmt.Errorf("scan document limit: %w", err)
		}
		changed = append(changed, c)
	}
	return changed, rows.Err()
}
