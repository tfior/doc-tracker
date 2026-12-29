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

// These tests cover what a document records about its subject, their parents
// and spouse (domain model, rules 58 to 63).

var recordedRoles = []string{"subject", "father", "mother", "spouse"}

func recordedOf(d map[string]any, role string) map[string]any {
	r, _ := d["recorded"].(map[string]any)[role].(map[string]any)
	return r
}

func docURL(caseID, docID string) string { return casePath(caseID) + "/documents/" + docID }

func (e *env) saveDoc(t *testing.T, caseID, docID string, body map[string]any) map[string]any {
	t.Helper()
	rec := e.c.DoV("PATCH", docURL(caseID, docID), body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decode(t, rec)
}

func rec(role string, details any) map[string]any {
	return map[string]any{"recorded": map[string]any{role: details}}
}

// Scenario 1
func TestRecorded_EachIndividual(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	doc := e.createDocumentWith(t, c, e.createPerson(t, c, "Anna"), map[string]any{"document_type": "other"})["id"].(string)
	d := e.get(t, c, "documents", doc)
	for _, role := range append(recordedRoles, "spouse_father", "spouse_mother") {
		assert.Contains(t, d["recorded"], role)
		assert.Nil(t, recordedOf(d, role), role)
	}

	for _, role := range recordedRoles {
		t.Run(role, func(t *testing.T) {
			others := e.get(t, c, "documents", doc)["recorded"].(map[string]any)

			d := e.saveDoc(t, c, doc, rec(role, map[string]any{"name": " Maria Bianchi ", "birth_date": "1896-08", "age": 24, "birth_place": "Napoli"}))
			assert.Equal(t, map[string]any{"name": "Maria Bianchi", "birth_date": "1896-08", "age": 24.0, "birth_place": "Napoli", "birth_window": nil},
				recordedOf(d, role))
			p := "recorded." + role + "."
			assert.ElementsMatch(t, []testhelpers.Change{
				{Field: p + "name", To: "Maria Bianchi"}, {Field: p + "birth_date", To: "1896-08"},
				{Field: p + "age", To: 24.0}, {Field: p + "birth_place", To: "Napoli"},
			}, e.lastEntry(t, c, "document", doc).Changes)

			d = e.saveDoc(t, c, doc, rec(role, map[string]any{"name": "Mary Bianchi", "age": 0}))
			assert.Equal(t, map[string]any{"name": "Mary Bianchi", "birth_date": nil, "age": 0.0, "birth_place": nil, "birth_window": nil},
				recordedOf(d, role), "what is sent replaces everything about them")
			for other, was := range others {
				if other != role {
					assert.Equal(t, was, d["recorded"].(map[string]any)[other], other)
				}
			}
		})
	}
	d = e.saveDoc(t, c, doc, rec("father", nil))
	assert.Nil(t, recordedOf(d, "father"))
	d = e.saveDoc(t, c, doc, rec("mother", map[string]any{"name": " ", "birth_place": ""}))
	assert.Nil(t, recordedOf(d, "mother"), "nothing but blanks clears them")
	assert.NotNil(t, recordedOf(d, "spouse"))
	assert.NotNil(t, recordedOf(e.get(t, c, "documents", doc), "subject"))
}

// Scenario 2
func TestRecorded_InvalidRefused(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	person := e.createPerson(t, c, "Anna")
	doc := e.createDocument(t, c, person, "")
	for name, tc := range map[string]struct {
		body  map[string]any
		field string
	}{
		"date":             {rec("father", map[string]any{"birth_date": "4/3/1921"}), "recorded.father.birth_date"},
		"blank date":       {rec("father", map[string]any{"birth_date": ""}), "recorded.father.birth_date"},
		"negative age":     {rec("mother", map[string]any{"age": -1}), "recorded.mother.age"},
		"unrealistic age":  {rec("mother", map[string]any{"age": 1921}), "recorded.mother.age"},
		"unknown role":     {rec("uncle", map[string]any{"name": "x"}), "recorded.uncle"},
		"marriage date":    {map[string]any{"recorded_marriage_date": "1946-02-30"}, "recorded_marriage_date"},
		"spouse's parents": {rec("spouse_father", map[string]any{"name": "x"}), "recorded.spouse_father"},
	} {
		t.Run(name, func(t *testing.T) {
			tc.body["title"] = "Changed"
			assertFieldError(t, e.c.DoV("PATCH", docURL(c, doc), tc.body), tc.field)
			tc.body["person_id"], tc.body["document_type"] = person, "other"
			assertFieldError(t, e.c.Do("POST", casePath(c)+"/documents", tc.body), tc.field)
		})
	}
	for _, details := range []map[string]any{{"age": "25"}, {"age": 24.5}, {"surname": "x"}, {"birth_window": nil}} {
		assert.Equal(t, http.StatusBadRequest, e.c.DoV("PATCH", docURL(c, doc), rec("father", details)).Code, details)
	}
	assert.Len(t, e.list(t, casePath(c)+"/documents"), 1)
	assert.Equal(t, 1.0, e.get(t, c, "documents", doc)["version"])
}

// Scenario 3
func TestRecorded_ChangeClearsTheCheck(t *testing.T) {
	e := newEnv(t)
	k := e.newCouple(t)
	start := map[string]any{"details_checked": true, "recorded_event_date": "1919-06-10", "recorded_marriage_date": "1919", "recorded": map[string]any{}}
	roles := append(recordedRoles, "spouse_father", "spouse_mother")
	for _, role := range roles {
		start["recorded"].(map[string]any)[role] = map[string]any{"name": "x", "age": 30}
	}
	changes := map[string]map[string]any{
		"event date": {"recorded_event_date": "1919-06-11"}, "marriage date": {"recorded_marriage_date": nil},
	}
	for _, role := range roles {
		changes[role] = rec(role, map[string]any{"name": "x", "age": 31})
		changes[role+" cleared"] = rec(role, nil)
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, true, e.saveDoc(t, k.c, k.certificate, start)["details_checked"])
			unchecked := map[string]any{}
			for f, v := range start {
				if f != "details_checked" {
					unchecked[f] = v
				}
			}
			assert.Equal(t, true, e.saveDoc(t, k.c, k.certificate, unchecked)["details_checked"], "the same values again")
			assert.Equal(t, false, e.saveDoc(t, k.c, k.certificate, change)["details_checked"])

			e.saveDoc(t, k.c, k.certificate, start)
			change["details_checked"] = true
			assert.Equal(t, true, e.saveDoc(t, k.c, k.certificate, change)["details_checked"], "checked again in the same save")
		})
	}
}

// Scenario 4
func TestRecorded_ChangeEndsSignOff(t *testing.T) {
	f := newSignedFamily(t)
	f.patch(f.docPath(f.annaDoc), rec("mother", map[string]any{"name": "Maria Bianchi"}))
	f.assertStatus(f.app1, "preparing", 2, 3)
	reason := f.app(f.app1)["sign_off"].(map[string]any)["end_reasons"].([]any)[0].(map[string]any)
	assert.Equal(t, "document_not_ready", reason["code"])
}

// Scenario 5
func TestRecorded_BirthWindow(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	doc := e.createDocument(t, c, e.createPerson(t, c, "Anna"), "")
	for _, tc := range []struct {
		on               string
		age              int
		earliest, latest string
	}{
		{"1921-06-10", 25, "1895-06-11", "1896-06-10"},
		{"1946-06-06", 25, "1920-06-07", "1921-06-06"},
		{"1921-06-10", 0, "1920-06-11", "1921-06-10"},
		{"1921-01-01", 25, "1895-01-02", "1896-01-01"},
		{"1921-12-31", 25, "1896-01-01", "1896-12-31"},
		{"1944-02-29", 25, "1918-03-01", "1919-02-28"},
		{"1944-02-29", 24, "1919-03-01", "1920-02-29"},
		{"1945-02-28", 24, "1920-02-29", "1921-02-28"},
	} {
		body := rec("father", map[string]any{"age": tc.age})
		body["recorded_event_date"] = tc.on
		assert.Equal(t, map[string]any{"earliest": tc.earliest, "latest": tc.latest},
			recordedOf(e.saveDoc(t, c, doc, body), "father")["birth_window"], "%d on %s", tc.age, tc.on)
	}
	d := e.saveDoc(t, c, doc, rec("mother", map[string]any{"birth_date": "1890"}))
	assert.Nil(t, recordedOf(d, "mother")["birth_window"], "no age, no window")
}

// Scenario 6
func TestRecorded_WindowUsesRecordedDateThenEvent(t *testing.T) {
	e := newEnv(t)
	c := e.createCase(t)
	p := e.createPerson(t, c, "Anna")
	event := e.createEventWith(t, c, p, map[string]any{"event_type": "marriage", "event_date": map[string]any{"value": "1946-06-06", "qualifier": "exact"}})["id"].(string)
	doc := e.createDocument(t, c, p, event)
	earliest := func(body map[string]any) any {
		w, _ := recordedOf(e.saveDoc(t, c, doc, body), "subject")["birth_window"].(map[string]any)
		return w["earliest"]
	}
	assert.Equal(t, "1920-06-07", earliest(rec("subject", map[string]any{"age": 25})), "from the event")
	assert.Equal(t, "1920-06-06", earliest(map[string]any{"recorded_event_date": "1946-06-05"}), "from the document")
	assert.Nil(t, earliest(map[string]any{"recorded_event_date": "1946-06"}), "the document's date is not a full one")

	e.saveDoc(t, c, doc, map[string]any{"recorded_event_date": nil})
	for _, date := range []any{
		nil, map[string]any{"value": "1946", "qualifier": "exact"}, map[string]any{"value": "1946-06-06", "qualifier": "about"},
	} {
		require.Equal(t, http.StatusOK, e.c.DoV("PATCH", casePath(c)+"/life-events/"+event, map[string]any{"event_date": date}).Code)
		assert.Nil(t, recordedOf(e.get(t, c, "documents", doc), "subject")["birth_window"], date)
	}
	d := e.saveDoc(t, c, doc, map[string]any{"life_event_id": nil})
	assert.Nil(t, recordedOf(d, "subject")["birth_window"], "no event")
}

// bothSides is a shared marriage's certificate recording everyone.
func (e *env) bothSides(t *testing.T, k couple) {
	t.Helper()
	e.saveDoc(t, k.c, k.certificate, map[string]any{"details_checked": true, "recorded": map[string]any{
		"subject": map[string]any{"name": "Giuseppe"}, "father": map[string]any{"name": "Antonio"}, "mother": map[string]any{"name": "Rosa"},
		"spouse": map[string]any{"name": "Maria"}, "spouse_father": map[string]any{"name": "Carlo"},
	}})
}

func (e *env) recordedNames(t *testing.T, k couple) map[string]string {
	t.Helper()
	out := map[string]string{}
	d := e.get(t, k.c, "documents", k.certificate)
	for role := range d["recorded"].(map[string]any) {
		if r := recordedOf(d, role); r != nil {
			out[role] = r["name"].(string)
		}
	}
	return out
}

// Scenario 8
func TestRecorded_SpouseParentsKeptWhenNoLongerShared(t *testing.T) {
	e := newEnv(t)
	k := e.newCouple(t)
	e.bothSides(t, k)
	require.Equal(t, http.StatusOK, e.c.DoV("PATCH", casePath(k.c)+"/life-events/"+k.marriage, map[string]any{"spouse_person_id": nil}).Code)

	assert.Equal(t, "Carlo", e.recordedNames(t, k)["spouse_father"])
	e.saveDoc(t, k.c, k.certificate, map[string]any{"title": "Still saves"})
	assertFieldError(t, e.c.DoV("PATCH", docURL(k.c, k.certificate), rec("spouse_father", map[string]any{"name": "x"})), "recorded.spouse_father")
	e.saveDoc(t, k.c, k.certificate, rec("spouse_father", nil))
}

// The details of the two sides change places when a shared marriage passes to
// the other spouse, whether they inherit it or a user moves it.
func TestRecorded_SidesSwitchWithTheMarriage(t *testing.T) {
	switched := map[string]string{"subject": "Maria", "father": "Carlo", "spouse": "Giuseppe", "spouse_father": "Antonio", "spouse_mother": "Rosa"}
	for name, move := range map[string]func(e *env, k couple){
		"deleted": func(e *env, k couple) {
			e.trash(t, casePath(k.c)+"/people/"+k.giuseppe)
			e.permanentlyDelete(t, casePath(k.c)+"/people/"+k.giuseppe)
		},
		"moved": func(e *env, k couple) {
			rec := e.c.DoV("PATCH", casePath(k.c)+"/life-events/"+k.marriage, map[string]any{"person_id": k.maria, "spouse_person_id": k.giuseppe})
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			k := e.newCouple(t)
			e.bothSides(t, k)
			move(e, k)

			assert.Equal(t, switched, e.recordedNames(t, k))
			d := e.get(t, k.c, "documents", k.certificate)
			assert.Equal(t, k.maria, d["person_id"])
			assert.Equal(t, true, d["details_checked"], "nothing recorded has changed")
			assert.Contains(t, e.lastEntry(t, k.c, "document", k.certificate).Changes,
				testhelpers.Change{Field: "recorded.subject.name", From: "Giuseppe", To: "Maria"})
		})
	}
	t.Run("moved to someone else", func(t *testing.T) {
		e := newEnv(t)
		k := e.newCouple(t)
		e.bothSides(t, k)
		before := e.recordedNames(t, k)
		carlo := e.createPerson(t, k.c, "Carlo")
		require.Equal(t, http.StatusOK, e.c.DoV("PATCH", casePath(k.c)+"/life-events/"+k.marriage, map[string]any{"person_id": carlo}).Code)
		assert.Equal(t, before, e.recordedNames(t, k))
	})
}
