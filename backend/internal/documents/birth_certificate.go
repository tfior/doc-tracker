// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package documents

import (
	"github.com/tfior/doc-tracker/platform"
)

// A birth certificate's event is its subject's birth, so the subject's birth
// date is stored once, as the recorded event date (rule 60). Everywhere above
// the store's tables, the subject's birth date is filled in from it.

const birthCertificate = "birth_certificate"

// fillBirthDate sets the birth date of a birth certificate's subject, as read
// from the store, from the recorded event date.
func (d *Document) fillBirthDate() {
	if d.DocumentType != birthCertificate {
		return
	}
	subject := IndividualDetails{}
	if d.Recorded[roleSubject] != nil {
		subject = d.Recorded[roleSubject].IndividualDetails
	}
	subject.BirthDate = d.RecordedEventDate
	d.Recorded[roleSubject] = nil
	if subject != (IndividualDetails{}) {
		d.Recorded[roleSubject] = &Individual{IndividualDetails: subject}
	}
}

// settleBirthDate completes a save so that the subject's birth date and the
// event date agree on a birth certificate, and refuses one where they do not.
// before is the document being changed, or nil for a new one. A change of type
// carries the date over, so that nothing recorded is lost by it.
func (in *UpdateDocumentInput) settleBirthDate(docType string, before *Document) error {
	var eventDate *string
	var subject *IndividualDetails
	wasBirthCertificate := false
	if before != nil {
		eventDate = before.RecordedEventDate
		if before.Recorded[roleSubject] != nil {
			details := before.Recorded[roleSubject].IndividualDetails
			subject = &details
		}
		wasBirthCertificate = before.DocumentType == birthCertificate
	}
	sent, isSent := in.Recorded[roleSubject]

	if docType != birthCertificate {
		// The subject's birth date now has to be stored as their own.
		if wasBirthCertificate && !isSent && subject != nil {
			in.setSubject(subject)
		}
		return nil
	}

	if !wasBirthCertificate && !isSent && !in.RecordedEventDate.Set &&
		eventDate == nil && subject != nil && subject.BirthDate != nil {
		in.RecordedEventDate = platform.NullString{Set: true, Valid: true, Value: *subject.BirthDate}
	}
	if in.RecordedEventDate.Set {
		eventDate = nil
		if in.RecordedEventDate.Valid {
			eventDate = &in.RecordedEventDate.Value
		}
	}

	switch {
	case isSent:
		if sent != nil && sent.BirthDate != nil && !sameText(sent.BirthDate, eventDate) {
			return platform.InvalidField("recorded.subject.birth_date", "invalid_value",
				"On a birth certificate, this is the event date. Change the event date instead.")
		}
		subject = sent
	case !wasBirthCertificate && subject != nil && subject.BirthDate != nil && !sameText(subject.BirthDate, eventDate):
		return platform.InvalidField("document_type", "invalid_value",
			"A birth certificate has one date for the event and the birth, but this document records two. Make them agree first.")
	}

	details := IndividualDetails{}
	if subject != nil {
		details = *subject
	}
	details.BirthDate = eventDate
	if details == (IndividualDetails{}) {
		in.setSubject(nil)
	} else {
		in.setSubject(&details)
	}
	return nil
}

// storedOnce leaves the subject's birth date out of what is saved for a birth
// certificate, whose event date already holds it.
func (in UpdateDocumentInput) storedOnce(docType string) UpdateDocumentInput {
	subject := in.Recorded[roleSubject]
	if docType != birthCertificate || subject == nil {
		return in
	}
	details := *subject
	details.BirthDate = nil
	if details == (IndividualDetails{}) {
		in.setSubject(nil)
	} else {
		in.setSubject(&details)
	}
	return in
}

// setSubject replaces the subject's details, leaving the caller's map alone.
func (in *UpdateDocumentInput) setSubject(details *IndividualDetails) {
	recorded := map[string]*IndividualDetails{}
	for role, d := range in.Recorded {
		recorded[role] = d
	}
	recorded[roleSubject] = details
	in.Recorded = recorded
}

func sameText(a, b *string) bool {
	return a == b || a != nil && b != nil && *a == *b
}
