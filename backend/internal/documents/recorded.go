// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package documents

import (
	"reflect"
	"strings"
	"time"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

// The individuals a Document can record details of, by their role relative to
// its subject. The spouse's parents are for shared marriages only (rule 61).
const (
	roleSubject      = "subject"
	roleFather       = "father"
	roleMother       = "mother"
	roleSpouse       = "spouse"
	roleSpouseFather = "spouse_father"
	roleSpouseMother = "spouse_mother"
)

var recordedRoles = []string{roleSubject, roleFather, roleMother, roleSpouse, roleSpouseFather, roleSpouseMother}

// otherSide is each role as seen from the other spouse of a shared marriage.
var otherSide = map[string]string{
	roleSubject: roleSpouse, roleFather: roleSpouseFather, roleMother: roleSpouseMother,
	roleSpouse: roleSubject, roleSpouseFather: roleFather, roleSpouseMother: roleMother,
}

// maxAge is the oldest age accepted, which catches a year typed as an age.
const maxAge = 150

// IndividualDetails is what a Document records about one individual.
type IndividualDetails struct {
	Name       *string `json:"name"`
	BirthDate  *string `json:"birth_date"`
	Age        *int    `json:"age"`
	BirthPlace *string `json:"birth_place"`
}

// Individual is one individual in a Document response. BirthWindow is derived.
type Individual struct {
	IndividualDetails
	BirthWindow *BirthWindow `json:"birth_window"`
}

// Recorded holds the individuals a Document records, by role. Every role is
// present; one with nothing recorded is nil.
type Recorded map[string]*Individual

// BirthWindow is the span of birth dates a recorded age implies, inclusive.
type BirthWindow struct {
	Earliest string `json:"earliest"`
	Latest   string `json:"latest"`
}

// validateRecorded checks the individuals of a request, trimming their text.
// One with nothing in it becomes nil, which clears it.
func validateRecorded(v *platform.Validator, recorded map[string]*IndividualDetails) {
	for _, role := range recordedRoles {
		in := recorded[role]
		if in == nil {
			continue
		}
		in.Name, in.BirthPlace = trimmed(in.Name), trimmed(in.BirthPlace)
		if in.BirthDate != nil {
			v.PartialDate("recorded."+role+".birth_date", platform.NullString{Set: true, Valid: true, Value: *in.BirthDate})
		}
		if in.Age != nil && (*in.Age < 0 || *in.Age > maxAge) {
			v.Add("recorded."+role+".age", "invalid_value", "Enter an age between 0 and 150.")
		}
		if *in == (IndividualDetails{}) {
			recorded[role] = nil
		}
	}
	for role := range recorded {
		if otherSide[role] == "" {
			v.Add("recorded."+role, "unknown_field", "A document does not record this individual.")
		}
	}
}

// trimmed is the text without surrounding spaces, or nil when that is blank.
func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

// checkSpouseParents refuses details of the spouse's parents on a Document
// that is not a shared marriage's (rule 61). Details already there may stay.
func checkSpouseParents(input UpdateDocumentInput, d *Document) error {
	var v platform.Validator
	for _, role := range []string{roleSpouseFather, roleSpouseMother} {
		if input.Recorded[role] != nil && !d.sharedMarriage {
			v.Add("recorded."+role, "invalid_value",
				"The spouse's parents are recorded only for a marriage between two people in the case.")
		}
	}
	return v.Err()
}

// changesRecordedDetails reports whether a save would change any recorded
// detail of d. Sending a detail's current value is not a change.
func (in *UpdateDocumentInput) changesRecordedDetails(d *Document) bool {
	for _, f := range []struct {
		sent platform.NullString
		was  *string
	}{
		{in.RecordedEventDate, d.RecordedEventDate},
		{in.RecordedMarriageDate, d.RecordedMarriageDate},
	} {
		if f.sent.Set && (f.sent.Valid != (f.was != nil) || (f.sent.Valid && f.sent.Value != *f.was)) {
			return true
		}
	}
	for role, sent := range in.Recorded {
		var now, was IndividualDetails
		if sent != nil {
			now = *sent
		}
		if d.Recorded[role] != nil {
			was = d.Recorded[role].IndividualDetails
		}
		if !reflect.DeepEqual(now, was) {
			return true
		}
	}
	return false
}

// logFields adds each individual's details to what the activity log compares,
// named by role, such as "recorded.father.age".
func (r Recorded) logFields(fields activitylog.Fields) {
	for _, role := range recordedRoles {
		var d IndividualDetails
		if r[role] != nil {
			d = r[role].IndividualDetails
		}
		var age any
		if d.Age != nil {
			age = *d.Age
		}
		prefix := "recorded." + role + "."
		fields[prefix+"name"] = activitylog.Value(d.Name)
		fields[prefix+"birth_date"] = activitylog.Value(d.BirthDate)
		fields[prefix+"age"] = age
		fields[prefix+"birth_place"] = activitylog.Value(d.BirthPlace)
	}
}

// fromOtherSide is the same details as seen from the marriage's other spouse.
func (r Recorded) fromOtherSide() Recorded {
	out := Recorded{}
	for role, individual := range r {
		out[otherSide[role]] = individual
	}
	return out
}

// deriveBirthWindows sets the birth window each recorded age implies on the
// date the Document records for its event or, when that is blank, on its life
// event's date (rule 59).
func (d *Document) deriveBirthWindows() {
	on := d.exactEventDate
	if d.RecordedEventDate != nil {
		on = *d.RecordedEventDate
	}
	date, ok := platform.ParsePartialDate(on)
	for _, individual := range d.Recorded {
		if ok && individual != nil && individual.Age != nil {
			individual.BirthWindow = birthWindow(*individual.Age, date)
		}
	}
}

// birthWindow is the twelve months of birth that make someone this age on a
// date, or nil unless that is a full date.
func birthWindow(age int, on platform.PartialDate) *BirthWindow {
	if on.Day == 0 || on.Year-age-1 < 1 {
		return nil
	}
	return &BirthWindow{
		Earliest: yearsBefore(on, age+1).AddDate(0, 0, 1).Format(time.DateOnly),
		Latest:   yearsBefore(on, age).Format(time.DateOnly),
	}
}

// yearsBefore is the same day a number of years earlier; 28 February for a 29
// February that the earlier year does not have.
func yearsBefore(d platform.PartialDate, years int) time.Time {
	t := time.Date(d.Year-years, time.Month(d.Month), d.Day, 0, 0, 0, 0, time.UTC)
	if t.Day() != d.Day {
		return t.AddDate(0, 0, -t.Day())
	}
	return t
}
