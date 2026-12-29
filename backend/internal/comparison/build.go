// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package comparison

import (
	"cmp"
	"slices"

	"github.com/tfior/doc-tracker/platform"
)

const birthCertificate = "birth_certificate"

// provesOwnEvent are the documents that are the reference for the date of
// their own event.
var provesOwnEvent = map[string]bool{
	birthCertificate: true, "marriage_certificate": true, "death_certificate": true,
}

// build groups documents by person, in the order the scope lists the people.
func build(scope Scope, people []Person, events []LifeEvent, docs []Document) *Comparison {
	personByID := map[string]Person{}
	for _, p := range people {
		personByID[p.ID] = p
	}
	eventByID := map[string]LifeEvent{}
	for _, e := range events {
		eventByID[e.ID] = e
	}

	// Each document has one row, under the first person listed that it belongs
	// to; a shared marriage's belongs to both spouses.
	listed := map[string][]Document{}
	for _, d := range docs {
		if scope.DocumentIDs == nil && !d.Needed || scope.DocumentIDs != nil && !slices.Contains(scope.DocumentIDs, d.ID) {
			continue
		}
		spouseID := eventByID[d.LifeEventID].SpouseID
		for _, id := range scope.PersonIDs {
			if id == d.PersonID || id == spouseID {
				listed[id] = append(listed[id], d)
				break
			}
		}
	}

	c := &Comparison{People: []Group{}}
	for _, id := range scope.PersonIDs {
		p := personByID[id]
		g := Group{PersonID: id, Name: p.Name, Relatives: relatives(p, personByID, events, docs), Documents: []Row{}}
		own := listed[id]
		slices.SortStableFunc(own, func(x, y Document) int {
			return cmp.Or(
				trueFirst(x.DocumentType == birthCertificate, y.DocumentType == birthCertificate),
				blankLast(sortDate(x, eventByID), sortDate(y, eventByID)),
			)
		})
		for _, d := range own {
			g.Documents = append(g.Documents, row(d, id, eventByID))
		}
		c.People = append(c.People, g)
	}
	return c
}

func trueFirst(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return -1
	}
	return 1
}

// blankLast orders partial dates, with a missing one last.
func blankLast(x, y string) int {
	return cmp.Or(trueFirst(x != "", y != ""), cmp.Compare(x, y))
}

// sortDate is when a document's event took place: the event's date or, without
// one, the date the document records.
func sortDate(d Document, events map[string]LifeEvent) string {
	if e := events[d.LifeEventID]; e.Date != nil {
		return e.Date.Value
	}
	if d.EventDate != nil {
		return *d.EventDate
	}
	return ""
}

// row is a document as seen from the side of the person whose group it is in.
func row(d Document, personID string, events map[string]LifeEvent) Row {
	cell := func(role string) Cell { return Cell{Role: role, Recorded: d.Recorded[role]} }
	r := Row{
		DocumentID: d.ID, Title: d.Title, DocumentType: d.DocumentType, Version: d.Version, DetailsChecked: d.DetailsChecked,
		EventDate: d.EventDate, EventDateIsReference: provesOwnEvent[d.DocumentType],
		BirthDateIsReference: d.DocumentType == birthCertificate, MarriageDate: d.MarriageDate,
		Person: cell("subject"), Father: cell("father"), Mother: cell("mother"), Spouse: cell("spouse"),
	}
	if personID != d.PersonID {
		r.Person, r.Spouse = r.Spouse, r.Person
		r.Father, r.Mother = cell("spouse_father"), cell("spouse_mother")
	}
	if e, ok := events[d.LifeEventID]; ok {
		r.LifeEvent = &RowEvent{ID: e.ID, EventType: e.EventType, Date: e.Date, Version: e.Version,
			DateDiffers: d.EventDate != nil && dateDiffers(*d.EventDate, e.Date)}
	}
	return r
}

// dateDiffers reports whether an event is missing its date or has one that a
// document's recorded date does not agree with. A recorded date that is only
// less precise agrees; one that settles an uncertain date does not.
func dateDiffers(recorded string, event *platform.QualifiedDate) bool {
	r, ok := platform.ParsePartialDate(recorded)
	if !ok {
		return false
	}
	if event == nil {
		return true
	}
	earliest, hasEarliest := event.Earliest()
	latest, hasLatest := event.Latest()
	if !hasEarliest || !hasLatest {
		return true
	}
	if r.Earliest().Equal(earliest) && r.Latest().Equal(latest) {
		return event.Qualifier != "exact"
	}
	covers := !r.Earliest().After(earliest) && !r.Latest().Before(latest)
	return !covers
}

// relatives are a person's parents, then the spouses they are linked to, whose
// own birth certificate records something about them.
func relatives(p Person, people map[string]Person, events []LifeEvent, docs []Document) []Relative {
	out := []Relative{}
	add := func(relation, id string) {
		relative, ok := people[id]
		if !ok || slices.ContainsFunc(out, func(r Relative) bool { return r.PersonID == id }) {
			return
		}
		for _, d := range docs {
			if d.PersonID == id && d.DocumentType == birthCertificate && d.Needed && d.Recorded["subject"] != nil {
				out = append(out, Relative{Relation: relation, PersonID: id, Name: relative.Name, Recorded: *d.Recorded["subject"]})
				return
			}
		}
	}
	for _, id := range p.ParentIDs {
		add(relationParent, id)
	}
	for _, e := range events {
		switch {
		case e.SpouseID == "":
		case e.PersonID == p.ID:
			add(relationSpouse, e.SpouseID)
		case e.SpouseID == p.ID:
			add(relationSpouse, e.PersonID)
		}
	}
	return out
}
