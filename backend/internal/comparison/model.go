// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package comparison assembles what documents record about the people on a
// claim line or in an application, so it can be compared (domain rule 62). It
// owns no tables: everything comes from other modules through interfaces.
package comparison

import "github.com/tfior/doc-tracker/platform"

// Comparison is a group for each person, in order.
type Comparison struct {
	People []Group `json:"people"`
}

// Group is one person's documents, one row each.
type Group struct {
	PersonID string `json:"person_id"`
	Name     string `json:"name"`
	// Relatives are the person's parents and linked spouses with details
	// recorded on their own birth certificate.
	Relatives []Relative `json:"relatives"`
	Documents []Row      `json:"documents"`
}

// The relations of a Relative. The case does not record which parent is the
// father.
const (
	relationParent = "parent"
	relationSpouse = "spouse"
)

// Relative is a parent or spouse, as their own birth certificate records them.
type Relative struct {
	Relation string     `json:"relation"`
	PersonID string     `json:"person_id"`
	Name     string     `json:"name"`
	Recorded Individual `json:"recorded"`
}

// Row is what one document records, seen from the side of its group's person.
type Row struct {
	DocumentID     string `json:"document_id"`
	Title          string `json:"title"`
	DocumentType   string `json:"document_type"`
	Version        int    `json:"version"`
	DetailsChecked bool   `json:"details_checked"`

	EventDate *string `json:"event_date"`
	// EventDateIsReference marks the certificate that proves its own event's
	// date, and BirthDateIsReference the one that proves the person's birth.
	EventDateIsReference bool    `json:"event_date_is_reference"`
	BirthDateIsReference bool    `json:"birth_date_is_reference"`
	MarriageDate         *string `json:"marriage_date"`

	LifeEvent *RowEvent `json:"life_event"`

	Person Cell `json:"person"`
	Father Cell `json:"father"`
	Mother Cell `json:"mother"`
	Spouse Cell `json:"spouse"`
}

// RowEvent is the life event a document is under.
type RowEvent struct {
	ID        string                  `json:"id"`
	EventType string                  `json:"event_type"`
	Date      *platform.QualifiedDate `json:"date"`
	Version   int                     `json:"version"`
	// DateDiffers is true when the event has no date, or one the document's
	// recorded date does not agree with. A recorded date that is only less
	// precise agrees.
	DateDiffers bool `json:"date_differs"`
}

// Cell is one individual on a row, with the role they are saved under.
type Cell struct {
	Role     string      `json:"role"`
	Recorded *Individual `json:"recorded"`
}

// Individual is what a document records about one individual.
type Individual struct {
	Name        *string      `json:"name"`
	BirthDate   *string      `json:"birth_date"`
	Age         *int         `json:"age"`
	BirthPlace  *string      `json:"birth_place"`
	BirthWindow *BirthWindow `json:"birth_window"`
}

// BirthWindow is the span of birth dates a recorded age implies.
type BirthWindow struct {
	Earliest string `json:"earliest"`
	Latest   string `json:"latest"`
}

// Person is what this module needs to know about a person in the case.
type Person struct {
	ID, Name  string
	ParentIDs []string
}

// LifeEvent is what this module needs to know about a life event. SpouseID is
// empty except for a marriage between two people in the case.
type LifeEvent struct {
	ID, EventType, PersonID, SpouseID string
	Date                              *platform.QualifiedDate
	Version                           int
}

// Document is what this module needs to know about a document.
type Document struct {
	ID, Title, DocumentType string
	PersonID, LifeEventID   string
	Version                 int
	Needed, DetailsChecked  bool
	EventDate, MarriageDate *string
	// Recorded is by role: subject, father, mother, spouse, spouse_father and
	// spouse_mother.
	Recorded map[string]*Individual
}

// Scope is whose documents are compared. DocumentIDs, when not nil, are the
// only documents included; otherwise it is every one the people have, except
// those not needed.
type Scope struct {
	PersonIDs   []string
	DocumentIDs []string
}
