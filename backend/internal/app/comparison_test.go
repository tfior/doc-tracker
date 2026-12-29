// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// These tests cover the comparison of recorded details for a claim line or an
// application (domain model, rule 62).

func (f *family) compare(filter, id string) []map[string]any {
	f.t.Helper()
	body := f.ok(f.c.Do("GET", casePath(f.id)+"/comparison?"+filter+"="+id, nil))
	out := []map[string]any{}
	for _, p := range body["people"].([]any) {
		out = append(out, p.(map[string]any))
	}
	return out
}

func (f *family) compareLine(id string) []map[string]any {
	f.t.Helper()
	return f.compare("claim_line_id", id)
}

func groupPeople(groups []map[string]any) []string {
	out := []string{}
	for _, g := range groups {
		out = append(out, g["person_id"].(string))
	}
	return out
}

func groupOf(t *testing.T, groups []map[string]any, person string) map[string]any {
	t.Helper()
	for _, g := range groups {
		if g["person_id"] == person {
			return g
		}
	}
	require.Fail(t, "no group for the person")
	return nil
}

func rowsOf(t *testing.T, groups []map[string]any, person string) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, r := range groupOf(t, groups, person)["documents"].([]any) {
		out = append(out, r.(map[string]any))
	}
	return out
}

func rowIDs(t *testing.T, groups []map[string]any, person string) []string {
	t.Helper()
	out := []string{}
	for _, r := range rowsOf(t, groups, person) {
		out = append(out, r["document_id"].(string))
	}
	return out
}

func recordedName(cell any) any {
	r, ok := cell.(map[string]any)["recorded"].(map[string]any)
	if !ok {
		return nil
	}
	return r["name"]
}

// docOf creates a document of a type under an event, with the given fields.
func (f *family) docOf(person, docType, event string, fields map[string]any) string {
	f.t.Helper()
	body := map[string]any{"person_id": person, "document_type": docType, "title": docType}
	if event != "" {
		body["life_event_id"] = event
	}
	for k, v := range fields {
		body[k] = v
	}
	return f.c.MustCreate(f.t, casePath(f.id)+"/documents", body)
}

func (f *family) event(person, kind, date string, fields map[string]any) string {
	f.t.Helper()
	body := map[string]any{"event_type": kind}
	if date != "" {
		body["event_date"] = map[string]any{"value": date, "qualifier": "exact"}
	}
	for k, v := range fields {
		body[k] = v
	}
	return f.createEventWith(f.t, f.id, person, body)["id"].(string)
}

// Scenarios 9 and 14
func TestComparison_ClaimLine(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	anna, trashed := f.createDocument(t, f.id, f.anna, ""), f.createDocument(t, f.id, f.anna, "")
	notNeeded, notSubmitted := f.createDocument(t, f.id, f.anna, ""), f.createDocument(t, f.id, f.anna, "")
	f.createDocument(t, f.id, f.lucia, "")
	f.createDocument(t, f.id, f.sofi, "")
	f.trash(t, f.docPath(trashed))
	f.patch(f.docPath(notNeeded), map[string]any{"official_copy_status_id": f.statusID(t, "official_copy", "Not Required")})
	f.patch(f.docPath(notSubmitted), map[string]any{"for_submission": false})

	groups := f.compareLine(line)
	assert.Equal(t, []string{f.giuseppe, f.anna, f.emily}, groupPeople(groups))
	assert.Equal(t, "Anna Rossi", groups[1]["name"])
	assert.Equal(t, []string{anna, notSubmitted}, rowIDs(t, groups, f.anna))
	assert.Empty(t, rowIDs(t, groups, f.giuseppe), "no documents, but still a group")

	row := rowsOf(t, groups, f.anna)[0]
	assert.Equal(t, f.get(t, f.id, "documents", anna)["version"], row["version"])
	assert.Nil(t, row["life_event"])
	assert.Equal(t, "father", row["father"].(map[string]any)["role"])
	assert.Nil(t, row["father"].(map[string]any)["recorded"])

	f.archive(t, f.id)
	assert.Len(t, f.compareLine(line), 3, "an archived case can still be compared")
}

// Scenario 10
func TestComparison_Application(t *testing.T) {
	f := newFamily(t)
	f.newLine(f.emily, f.giuseppe)
	f.newLine(f.sofi, f.giuseppe)
	f.pursue(f.giuseppe)
	app := f.newApp("Both", f.sofi, f.emily)
	other := f.newApp("Other")
	anna := f.createDocument(t, f.id, f.anna, "")
	f.docOf(f.anna, "other", "", map[string]any{"for_submission": false})
	f.docOf(f.anna, "other", "", map[string]any{"limited_to_application_ids": []string{other}})
	emily := f.createDocument(t, f.id, f.emily, "")

	groups := f.compare("application_id", app)
	assert.Equal(t, []string{f.giuseppe, f.anna, f.emily, f.sofi}, groupPeople(groups), "shared ancestors once")
	assert.Equal(t, []string{anna}, rowIDs(t, groups, f.anna), "only the application's documents")
	assert.Equal(t, []string{emily}, rowIDs(t, groups, f.emily))
	assert.Empty(t, f.compare("application_id", other), "no applicants")
}

// Scenario 12
func TestComparison_RowOrder(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.anna)
	undated := f.docOf(f.anna, "other", "", nil)
	death := f.docOf(f.anna, "death_certificate", f.event(f.anna, "death", "1990-11-02", nil), nil)
	recordedOnly := f.docOf(f.anna, "naturalization", f.event(f.anna, "naturalization", "", nil), map[string]any{"recorded_event_date": "1950"})
	marriage := f.docOf(f.anna, "marriage_certificate", f.event(f.anna, "marriage", "1946-06-06", nil), map[string]any{"recorded_event_date": "1999"})
	birth := f.docOf(f.anna, "birth_certificate", "", nil)

	assert.Equal(t, []string{birth, marriage, recordedOnly, death, undated}, rowIDs(t, f.compareLine(line), f.anna))
}

// Scenario 13
func TestComparison_SharedMarriageFromEitherSide(t *testing.T) {
	f := newFamily(t)
	marriage := f.event(f.giuseppe, "marriage", "1919-06-10", map[string]any{"spouse_person_id": f.lucia})
	named := func(n string) map[string]any { return map[string]any{"name": n} }
	doc := f.docOf(f.giuseppe, "marriage_certificate", marriage, map[string]any{"recorded": map[string]any{
		"subject": named("Giuseppe"), "father": named("Antonio"), "mother": named("Rosa"),
		"spouse": named("Lucia"), "spouse_father": named("Carlo"), "spouse_mother": named("Ada"),
	}})
	for _, tc := range []struct {
		root         string
		names, roles []any
	}{
		{f.giuseppe, []any{"Giuseppe", "Antonio", "Rosa", "Lucia"}, []any{"subject", "father", "mother", "spouse"}},
		{f.lucia, []any{"Lucia", "Carlo", "Ada", "Giuseppe"}, []any{"spouse", "spouse_father", "spouse_mother", "subject"}},
	} {
		groups := f.compareLine(f.newLine(f.emily, tc.root))
		require.Equal(t, []string{doc}, rowIDs(t, groups, tc.root))
		row := rowsOf(t, groups, tc.root)[0]
		for i, cell := range []string{"person", "father", "mother", "spouse"} {
			assert.Equal(t, tc.names[i], recordedName(row[cell]), cell)
			assert.Equal(t, tc.roles[i], row[cell].(map[string]any)["role"], cell)
		}
	}
}

// Scenario 15
func TestComparison_Relatives(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	marriage := f.event(f.giuseppe, "marriage", "1919-06-10", map[string]any{"spouse_person_id": f.lucia})
	f.docOf(f.giuseppe, "marriage_certificate", marriage, rec("subject", map[string]any{"name": "Not a birth certificate"}))
	blank := f.docOf(f.giuseppe, "birth_certificate", "", nil)
	assert.Empty(t, groupOf(t, f.compareLine(line), f.anna)["relatives"], "nothing recorded on a birth certificate")

	f.patch(f.docPath(blank), rec("subject", map[string]any{"name": "Giuseppe Rossi", "birth_date": "1894-05-12", "birth_place": "Napoli"}))
	lucia := f.docOf(f.lucia, "birth_certificate", "", rec("subject", map[string]any{"name": "Lucia Bianchi"}))

	groups := f.compareLine(line)
	relatives := func(person string) (out [][]any) {
		for _, r := range groupOf(t, groups, person)["relatives"].([]any) {
			r := r.(map[string]any)
			out = append(out, []any{r["relation"], r["person_id"], recordedName(r)})
		}
		return
	}
	assert.Equal(t, [][]any{{"spouse", f.lucia, "Lucia Bianchi"}}, relatives(f.giuseppe))
	assert.ElementsMatch(t, [][]any{{"parent", f.giuseppe, "Giuseppe Rossi"}, {"parent", f.lucia, "Lucia Bianchi"}}, relatives(f.anna))
	assert.Empty(t, relatives(f.emily), "Anna has no birth certificate")

	f.trash(t, f.docPath(lucia))
	groups = f.compareLine(line)
	assert.Empty(t, relatives(f.giuseppe))
}

// Scenario 16
func TestComparison_References(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.anna)
	for docType, want := range map[string][]any{
		"birth_certificate": {true, true}, "marriage_certificate": {true, false}, "death_certificate": {true, false},
		"naturalization": {false, false}, "divorce_record": {false, false}, "other": {false, false},
	} {
		doc := f.docOf(f.anna, docType, "", nil)
		for _, r := range rowsOf(t, f.compareLine(line), f.anna) {
			if r["document_id"] == doc {
				assert.Equal(t, want, []any{r["event_date_is_reference"], r["birth_date_is_reference"]}, docType)
			}
		}
	}
}

// Scenario 17
func TestComparison_EventDateDiffers(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.anna)
	event := f.event(f.anna, "marriage", "", nil)
	doc := f.docOf(f.anna, "marriage_certificate", event, nil)
	date := func(value, qualifier string) map[string]any {
		return map[string]any{"value": value, "qualifier": qualifier}
	}
	between := date("1945", "between")
	between["end"] = "1947"
	for _, tc := range []struct {
		name, recorded string
		event          any
		differs        bool
	}{
		{"nothing recorded", "", date("1946-06-06", "exact"), false},
		{"event has no date", "1946-06-06", nil, true},
		{"the same", "1946-06-06", date("1946-06-06", "exact"), false},
		{"a different day", "1946-06-05", date("1946-06-06", "exact"), true},
		{"only less precise", "1946", date("1946-06-06", "exact"), false},
		{"less precise and different", "1947", date("1946-06-06", "exact"), true},
		{"more precise", "1946-06-06", date("1946", "exact"), true},
		{"settles an about", "1946", date("1946", "about"), true},
		{"narrows a range", "1946-06-06", between, true},
		{"settles a before", "1946", date("1950", "before"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var recorded any
			if tc.recorded != "" {
				recorded = tc.recorded
			}
			f.patch(casePath(f.id)+"/life-events/"+event, map[string]any{"event_date": tc.event})
			f.patch(f.docPath(doc), map[string]any{"recorded_event_date": recorded})
			row := rowsOf(t, f.compareLine(line), f.anna)[0]
			got := row["life_event"].(map[string]any)
			assert.Equal(t, tc.differs, got["date_differs"])
			assert.Equal(t, tc.event, got["date"])
			assert.Equal(t, f.get(t, f.id, "life-events", event)["version"], got["version"])
			assert.Equal(t, recorded, row["event_date"])
		})
	}
}

// Scenario 18
func TestComparison_FilterRefused(t *testing.T) {
	f := newFamily(t)
	line, app := f.newLine(f.emily, f.giuseppe), f.newApp("A")
	other := f.createCase(t)
	otherApp := f.c.MustCreate(t, casePath(other)+"/applications", map[string]any{"name": "x", "venue_type": "court"})
	trashed := f.newLine(f.sofi, f.giuseppe)
	f.trash(t, f.line(trashed))

	status := func(caseID, query string) int { return f.c.Do("GET", casePath(caseID)+"/comparison"+query, nil).Code }
	assert.Equal(t, http.StatusBadRequest, status(f.id, ""))
	assert.Equal(t, http.StatusBadRequest, status(f.id, "?claim_line_id="+line+"&application_id="+app))
	assert.Equal(t, http.StatusBadRequest, status(f.id, "?claim_line_id=x"))
	assert.Equal(t, http.StatusNotFound, status(other, "?claim_line_id="+line))
	assert.Equal(t, http.StatusNotFound, status(f.id, "?application_id="+otherApp))
	assert.Equal(t, http.StatusNotFound, status(f.id, "?claim_line_id="+trashed))
	assert.Equal(t, http.StatusNotFound, status(missingID, "?claim_line_id="+line))
}
