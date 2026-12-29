// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tfior/doc-tracker/internal/testhelpers"
)

// These tests cover the one date a birth certificate has for its event and its
// subject's birth (domain model, rule 60).

// Scenario 1
func TestBirthCertificate_OneDate(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	birth := f.event(f.anna, "birth", "1938-05-04", nil)
	doc := f.docOf(f.anna, "birth_certificate", birth, map[string]any{
		"recorded_event_date": "1938-05-04", "recorded": map[string]any{"subject": map[string]any{"name": "Anna Rossi"}}})
	assertDate := func(want any) {
		t.Helper()
		d := f.get(t, f.id, "documents", doc)
		assert.Equal(t, want, d["recorded_event_date"])
		assert.Equal(t, want, recordedOf(d, "subject")["birth_date"])
		assert.Equal(t, "Anna Rossi", recordedOf(d, "subject")["name"])
		row := rowsOf(t, f.compareLine(line), f.anna)[0]
		assert.Equal(t, want, row["event_date"])
		assert.Equal(t, want, row["person"].(map[string]any)["recorded"].(map[string]any)["birth_date"])
	}
	assertDate("1938-05-04")
	d := f.saveDoc(t, f.id, doc, map[string]any{"recorded_event_date": "1938-05-02"})
	assert.Equal(t, "1938-05-02", recordedOf(d, "subject")["birth_date"], "in the save's own response")
	assertDate("1938-05-02")

	body := rec("subject", map[string]any{"name": "Anna Rossi", "birth_date": "1938-05-03"})
	body["recorded_event_date"] = "1938-05-03"
	f.saveDoc(t, f.id, doc, body)
	assertDate("1938-05-03")

	f.saveDoc(t, f.id, doc, rec("subject", map[string]any{"name": "Anna Rossi"}))
	assertDate("1938-05-03")
	f.saveDoc(t, f.id, doc, map[string]any{"recorded_event_date": nil})
	assertDate(nil)

	d = f.saveDoc(t, f.id, doc, map[string]any{"recorded_event_date": "1938", "recorded": map[string]any{"subject": nil}})
	assert.Equal(t, "1938", recordedOf(d, "subject")["birth_date"], "with nothing else recorded about them")
}

// Scenario 2
func TestBirthCertificate_DifferentBirthDateRefused(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	person := e.createPerson(t, c, "Anna")
	doc := e.createDocumentWith(t, c, person, map[string]any{"recorded_event_date": "1938-05-02"})["id"].(string)
	for name, body := range map[string]map[string]any{
		"from the saved date": {"recorded": map[string]any{"subject": map[string]any{"birth_date": "1938-05-04"}}},
		"from the sent date": {"recorded_event_date": "1938-05-03",
			"recorded": map[string]any{"subject": map[string]any{"birth_date": "1938-05-02"}}},
		"from a cleared date": {"recorded_event_date": nil,
			"recorded": map[string]any{"subject": map[string]any{"birth_date": "1938-05-02"}}},
	} {
		t.Run(name, func(t *testing.T) {
			body["title"] = "Changed"
			assertFieldError(t, e.c.DoV("PATCH", docURL(c, doc), body), "recorded.subject.birth_date")
			d := e.get(t, c, "documents", doc)
			assert.Equal(t, 1.0, d["version"])
			assert.Equal(t, "1938-05-02", d["recorded_event_date"])

			body["person_id"], body["document_type"] = person, "birth_certificate"
			assertFieldError(t, e.c.Do("POST", casePath(c)+"/documents", body), "recorded.subject.birth_date")
		})
	}
	assert.Len(t, e.list(t, casePath(c)+"/documents"), 1)
}

// Scenario 3
func TestBirthCertificate_ChangeClearsTheCheckAndIsLoggedOnce(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	doc := e.createDocumentWith(t, c, e.createPerson(t, c, "Anna"), map[string]any{
		"details_checked": true, "recorded_event_date": "1938-05-04",
		"recorded": map[string]any{"subject": map[string]any{"name": "Anna", "birth_date": "1938-05-04"}}})["id"].(string)

	d := e.saveDoc(t, c, doc, rec("subject", map[string]any{"name": "Anna", "birth_date": "1938-05-04"}))
	assert.Equal(t, true, d["details_checked"], "the same values again")
	d = e.saveDoc(t, c, doc, map[string]any{"recorded_event_date": "1938-05-02"})
	assert.Equal(t, false, d["details_checked"])

	changed := []testhelpers.Change{}
	for _, change := range e.lastEntry(t, c, "document", doc).Changes {
		if change.Field != "details_checked" && change.Field != "details_checked_by" {
			changed = append(changed, change)
		}
	}
	assert.Equal(t, []testhelpers.Change{{Field: "recorded_event_date", From: "1938-05-04", To: "1938-05-02"}}, changed)
}

// Scenario 4
func TestBirthCertificate_ParentsKeepTheirOwnDates(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	doc := e.createDocumentWith(t, c, e.createPerson(t, c, "Anna"), map[string]any{"recorded_event_date": "1938-05-02",
		"recorded": map[string]any{"father": map[string]any{"birth_date": "1903"}, "mother": map[string]any{"birth_date": "1909-01"}}})["id"].(string)
	d := e.saveDoc(t, c, doc, map[string]any{"recorded_event_date": "1938-05-04"})
	assert.Equal(t, "1903", recordedOf(d, "father")["birth_date"])
	assert.Equal(t, "1909-01", recordedOf(d, "mother")["birth_date"])
	d = e.saveDoc(t, c, doc, rec("father", map[string]any{"birth_date": "1904"}))
	assert.Equal(t, "1938-05-04", d["recorded_event_date"])
}

// Scenario 5
func TestBirthCertificate_OtherTypesKeepTwoDates(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	person := e.createPerson(t, c, "Anna")
	for _, docType := range []string{"marriage_certificate", "death_certificate", "naturalization", "other"} {
		doc := e.createDocumentWith(t, c, person, map[string]any{"document_type": docType, "recorded_event_date": "1975-06-12",
			"recorded": map[string]any{"subject": map[string]any{"birth_date": "1938-02-05"}}})["id"].(string)
		d := e.saveDoc(t, c, doc, map[string]any{"recorded_event_date": "1975-06-13"})
		assert.Equal(t, "1938-02-05", recordedOf(d, "subject")["birth_date"], docType)
		d = e.saveDoc(t, c, doc, rec("subject", map[string]any{"birth_date": "1938-02-06"}))
		assert.Equal(t, "1975-06-13", d["recorded_event_date"], docType)
	}
}

// Changing a document's type to or from a birth certificate loses nothing it
// records.
func TestBirthCertificate_ChangeOfType(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	doc := e.createDocumentWith(t, c, e.createPerson(t, c, "Anna"), map[string]any{"document_type": "other",
		"recorded": map[string]any{"subject": map[string]any{"name": "Anna", "birth_date": "1938-05-02"}}})["id"].(string)

	d := e.saveDoc(t, c, doc, map[string]any{"document_type": "birth_certificate"})
	assert.Equal(t, "1938-05-02", d["recorded_event_date"])
	assert.Equal(t, "1938-05-02", recordedOf(d, "subject")["birth_date"])

	e.saveDoc(t, c, doc, map[string]any{"details_checked": true})
	d = e.saveDoc(t, c, doc, map[string]any{"document_type": "death_certificate"})
	assert.Equal(t, "1938-05-02", recordedOf(d, "subject")["birth_date"])
	assert.Equal(t, "Anna", recordedOf(d, "subject")["name"])
	assert.Equal(t, true, d["details_checked"], "nothing recorded has changed")

	e.saveDoc(t, c, doc, map[string]any{"recorded_event_date": "2001-01-01"})
	assertFieldError(t, e.c.DoV("PATCH", docURL(c, doc), map[string]any{"document_type": "birth_certificate"}), "document_type")
	require.Equal(t, http.StatusOK, e.c.DoV("PATCH", docURL(c, doc), map[string]any{
		"document_type": "birth_certificate", "recorded_event_date": "1938-05-02"}).Code)
}
