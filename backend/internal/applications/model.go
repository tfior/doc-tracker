// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package applications

import (
	"time"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

// The statuses of an Application (domain rule 19). The first two are worked
// out; the last needs a user's sign-off.
const (
	StatusPreparing          = "preparing"
	StatusReadyForReview     = "ready_for_review"
	StatusReadyForSubmission = "ready_for_submission"
)

// Application is one submission: a venue and its applicants, with everything
// derived from the claim lines and documents behind it.
type Application struct {
	ID        string    `json:"id"`
	CaseID    string    `json:"case_id"`
	Name      string    `json:"name"`
	VenueType string    `json:"venue_type"`
	Venue     *string   `json:"venue"`
	Notes     *string   `json:"notes"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Applicants []Applicant `json:"applicants"`
	// SignOff is the current sign-off, or the last one that ended.
	SignOff *SignOff `json:"sign_off"`

	// Derived when the application is read; see derive.
	Status string `json:"status"`
	// DocumentIDs are its documents, in packet order.
	DocumentIDs    []string `json:"document_ids"`
	DocumentsReady int      `json:"documents_ready"`
	DocumentsTotal int      `json:"documents_total"`

	documents []PacketDocument
	// peopleOnLines is everyone on its applicants' pursued claim lines, in
	// packet order.
	peopleOnLines []string
}

// Applicant is a person taking part in an application.
type Applicant struct {
	PersonID string `json:"person_id"`
	Name     string `json:"name"`
	// InTrash is true while the person is in the trash.
	InTrash bool `json:"in_trash"`
	// ClaimLine is the line they claim through, or nil without a visible one.
	ClaimLine *PursuedLine `json:"claim_line"`
}

// PursuedLine is an applicant's pursued claim line.
type PursuedLine struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// Path is everyone on the line, from the root ancestor to the applicant.
	Path []string `json:"path"`
}

// SignOff is a user's statement that an application is ready to submit.
type SignOff struct {
	ID          string      `json:"id"`
	SignedOffBy UserRef     `json:"signed_off_by"`
	SignedOffAt time.Time   `json:"signed_off_at"`
	Note        *string     `json:"note"`
	EndedAt     *time.Time  `json:"ended_at"`
	EndedBy     *UserRef    `json:"ended_by"`
	EndReasons  []EndReason `json:"end_reasons"`

	basis basis
}

func (s *SignOff) current() bool { return s != nil && s.EndedAt == nil }

// UserRef names a user in a response.
type UserRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// EndReason is one reason a sign-off ended. Name is the applicant or document
// concerned, as it was called at the time.
type EndReason struct {
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
	// Status is a claim line's new status.
	Status string `json:"status,omitempty"`
}

// The codes of an EndReason.
const (
	reasonWithdrawn        = "withdrawn"
	reasonApplicantAdded   = "applicant_added"
	reasonApplicantRemoved = "applicant_removed"
	reasonClaimLineChanged = "claim_line_changed"
	reasonClaimLineStatus  = "claim_line_status"
	reasonDocumentAdded    = "document_added"
	reasonDocumentRemoved  = "document_removed"
	reasonDocumentNotReady = "document_not_ready"
)

// basis is what a sign-off covers. A claim line that has since become eligible
// is recorded as eligible, so that losing it again is noticed.
type basis struct {
	Applicants []basisApplicant `json:"applicants"`
	Documents  []basisDocument  `json:"documents"`
}

type basisApplicant struct {
	PersonID        string `json:"person_id"`
	Name            string `json:"name"`
	ClaimLineID     string `json:"claim_line_id"`
	ClaimLineStatus string `json:"claim_line_status"`
}

type basisDocument struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// PacketDocument is what this module needs to know about a document that is
// for submission and needed.
type PacketDocument struct {
	ID       string
	Title    string
	PersonID string
	// SpouseID is the linked spouse of the shared marriage the document is
	// under; empty for any other document.
	SpouseID string
	// EventDate is the start of its life event's date; empty when undated.
	EventDate string
	Ready     bool
	// LimitedTo are the only applications it is for; empty means every one
	// that needs it.
	LimitedTo []string
}

// Input is a new application, or a change to one, where a nil or unset field
// is left alone.
type Input struct {
	Version   int
	Name      *string
	VenueType *string
	Venue     platform.NullString
	Notes     platform.NullString
	// ApplicantIDs, when given, is the complete list of applicants.
	ApplicantIDs *[]string
}

// person is a person in the case, trashed ones included.
type person struct {
	id      string
	name    string
	visible bool
}

// logFields is what the activity log compares when an application changes.
func (a *Application) logFields() activitylog.Fields {
	ids := []string{}
	for _, p := range a.Applicants {
		ids = append(ids, p.PersonID)
	}
	return activitylog.Fields{
		"name": a.Name, "venue_type": a.VenueType,
		"venue": activitylog.Value(a.Venue), "notes": activitylog.Value(a.Notes),
		"applicant_person_ids": ids,
	}
}
