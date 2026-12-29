// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package claimlines

import (
	"time"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

type ClaimLine struct {
	ID                string `json:"id"`
	CaseID            string `json:"case_id"`
	ApplicantPersonID string `json:"applicant_person_id"`
	RootPersonID      string `json:"root_person_id"`
	// Path is everyone on the line, from the root ancestor to the applicant.
	Path []string `json:"path"`
	// Pursued is whether the root ancestor is the one the case pursues.
	Pursued   bool      `json:"pursued"`
	Status    string    `json:"status"`
	Notes     *string   `json:"notes"`
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateClaimLineInput is a new claim line. Path is needed only when more than
// one leads from the root ancestor to the applicant.
type CreateClaimLineInput struct {
	ApplicantPersonID string
	RootPersonID      string
	Path              []string
	Status            string
	Notes             platform.NullString
}

// PathRequiredError refuses a new claim line because more than one path leads
// from the root ancestor to the applicant and the request did not choose one.
type PathRequiredError struct {
	Paths [][]string
}

func (e *PathRequiredError) Error() string {
	return "More than one path leads from the root ancestor to the applicant. Choose which one this claim line follows."
}

// logFields is what the activity log compares when a claim line changes.
func (cl *ClaimLine) logFields() activitylog.Fields {
	return activitylog.Fields{"status": cl.Status, "notes": activitylog.Value(cl.Notes)}
}
