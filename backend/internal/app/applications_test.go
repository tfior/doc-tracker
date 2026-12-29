// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tfior/doc-tracker/internal/testhelpers"
)

// These tests cover applications: their documents, status, copies and
// sign-offs (domain model, rules 17 to 20).

func (f *family) appsPath() string         { return casePath(f.id) + "/applications" }
func (f *family) appPath(id string) string { return f.appsPath() + "/" + id }
func (f *family) docPath(id string) string { return casePath(f.id) + "/documents/" + id }

func (f *family) newApp(name string, applicants ...string) string {
	f.t.Helper()
	if applicants == nil {
		applicants = []string{}
	}
	return f.c.MustCreate(f.t, f.appsPath(),
		map[string]any{"name": name, "venue_type": "consulate", "applicant_person_ids": applicants})
}

func (f *family) app(id string) map[string]any {
	f.t.Helper()
	return f.get(f.t, f.id, "applications", id)
}

func (f *family) ok(rec *httptest.ResponseRecorder) map[string]any {
	f.t.Helper()
	require.Equal(f.t, http.StatusOK, rec.Code, rec.Body.String())
	return decode(f.t, rec)
}

func (f *family) patch(path string, body map[string]any) map[string]any {
	f.t.Helper()
	return f.ok(f.c.DoV("PATCH", path, body))
}

func (f *family) signOff(app string, note any) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.c.Do("POST", f.appPath(app)+"/sign-off", map[string]any{"version": version(f.t, f.app(app)), "note": note})
}

// finished is what makes a document ready.
func (f *family) finished() map[string]any {
	return map[string]any{
		"official_copy_status_id": f.statusID(f.t, "official_copy", "Complete"),
		"amendment_status_id":     f.statusID(f.t, "amendment", "Not Required"),
		"apostille_status_id":     f.statusID(f.t, "apostille", "Complete"),
		"translation_status_id":   f.statusID(f.t, "translation", "Complete"),
		"details_checked":         true,
	}
}

func (f *family) finish(docs ...string) {
	f.t.Helper()
	for _, d := range docs {
		f.patch(f.docPath(d), f.finished())
	}
}

func (f *family) readyDoc(person string) string {
	f.t.Helper()
	d := f.createDocument(f.t, f.id, person, "")
	f.finish(d)
	return d
}

func (f *family) docIDs(app string) []string {
	f.t.Helper()
	out := []string{}
	for _, id := range f.app(app)["document_ids"].([]any) {
		out = append(out, id.(string))
	}
	return out
}

// copies returns the applications a document is for, checking the count agrees.
func (f *family) copies(doc string) []string {
	f.t.Helper()
	d := f.get(f.t, f.id, "documents", doc)
	out := []string{}
	for _, id := range d["used_by_application_ids"].([]any) {
		out = append(out, id.(string))
	}
	assert.Equal(f.t, float64(len(out)), d["copies_required"])
	return out
}

func (f *family) assertStatus(app, status string, ready, total int, msg ...any) {
	f.t.Helper()
	a := f.app(app)
	assert.Equal(f.t, []any{status, float64(ready), float64(total)},
		[]any{a["status"], a["documents_ready"], a["documents_total"]}, msg...)
}

// readyFamily is a family pursuing Giuseppe, where Emily's application has one
// ready document each for her, Anna and Giuseppe, and her line is eligible.
type readyFamily struct {
	*family
	app1, line                     string
	emilyDoc, annaDoc, giuseppeDoc string
}

func newReadyFamily(t *testing.T) *readyFamily {
	t.Helper()
	f := &readyFamily{family: newFamily(t)}
	f.line = f.newLine(f.emily, f.giuseppe)
	f.patch(f.family.line(f.line), map[string]any{"status": "eligible"})
	f.pursue(f.giuseppe)
	f.emilyDoc, f.annaDoc, f.giuseppeDoc = f.readyDoc(f.emily), f.readyDoc(f.anna), f.readyDoc(f.giuseppe)
	f.app1 = f.newApp("Boston", f.emily)
	return f
}

func newSignedFamily(t *testing.T) *readyFamily {
	t.Helper()
	f := newReadyFamily(t)
	f.ok(f.signOff(f.app1, nil))
	return f
}

// ---------------------------------------------------------------------------
// Applications
// ---------------------------------------------------------------------------

// Scenario 1
func TestApplication_CreateEditDelete(t *testing.T) {
	f := newFamily(t)
	id := f.c.MustCreate(t, f.appsPath(), map[string]any{
		"name": " Chicago ", "venue_type": "consulate", "venue": "Consulate General, Chicago", "notes": "x",
		"applicant_person_ids": []string{f.emily},
	})
	a := f.app(id)
	assert.Equal(t, "Chicago", a["name"])
	assert.Equal(t, "Consulate General, Chicago", a["venue"])
	applicant := a["applicants"].([]any)[0].(map[string]any)
	assert.Equal(t, f.emily, applicant["person_id"])
	assert.Equal(t, "Emily Rossi", applicant["name"])

	updated := f.patch(f.appPath(id), map[string]any{"name": "Naples", "venue_type": "comune", "venue": nil, "applicant_person_ids": []string{f.sofi}})
	assert.Equal(t, "Naples", updated["name"])
	assert.Nil(t, updated["venue"])
	assert.Equal(t, "x", updated["notes"], "left out, so left alone")
	entry := f.lastEntry(t, f.id, "application", id)
	assert.ElementsMatch(t, []testhelpers.Change{
		{Field: "name", From: "Chicago", To: "Naples"}, {Field: "venue_type", From: "consulate", To: "comune"},
		{Field: "venue", From: "Consulate General, Chicago", To: nil},
		{Field: "applicant_person_ids", From: anys(f.emily), To: anys(f.sofi)},
	}, entry.Changes)

	rec := f.c.Do("PATCH", f.appPath(id), map[string]any{"version": 1, "name": "Stale"})
	require.Equal(t, http.StatusConflict, rec.Code)
	code, _ := errorBody(t, rec)
	assert.Equal(t, "version_conflict", code)

	f.trash(t, f.appPath(id))
	assert.Empty(t, f.list(t, f.appsPath()))
	assert.Equal(t, []string{"created", "updated", "permanently_deleted"}, f.entriesFor(t, f.id, "application", id))
	assert.Equal(t, http.StatusNotFound, f.c.Do("PATCH", f.appPath(id), map[string]any{"version": 2, "name": "x"}).Code)
	assert.Equal(t, http.StatusNotFound, f.c.Do("GET", casePath(missingID)+"/applications", nil).Code)
}

// Scenario 2
func TestApplication_InvalidInput(t *testing.T) {
	f := newFamily(t)
	f.trash(t, f.person(f.sofi))
	other := f.createPerson(t, f.createCase(t), "Carlo")
	valid := func(change map[string]any) map[string]any {
		body := map[string]any{"name": "x", "venue_type": "court"}
		for k, v := range change {
			body[k] = v
		}
		return body
	}
	for name, tc := range map[string]struct {
		body  map[string]any
		field string
	}{
		"no name":          {map[string]any{"venue_type": "court"}, "name"},
		"blank name":       {valid(map[string]any{"name": " "}), "name"},
		"no venue type":    {map[string]any{"name": "x"}, "venue_type"},
		"empty venue type": {valid(map[string]any{"venue_type": ""}), "venue_type"},
		"bad venue type":   {valid(map[string]any{"venue_type": "embassy"}), "venue_type"},
		"trashed person":   {valid(map[string]any{"applicant_person_ids": []string{f.sofi}}), "applicant_person_ids"},
		"other case":       {valid(map[string]any{"applicant_person_ids": []string{other}}), "applicant_person_ids"},
		"missing person":   {valid(map[string]any{"applicant_person_ids": []string{missingID}}), "applicant_person_ids"},
		"malformed":        {valid(map[string]any{"applicant_person_ids": []string{"x"}}), "applicant_person_ids"},
		"listed twice":     {valid(map[string]any{"applicant_person_ids": []string{f.emily, f.emily}}), "applicant_person_ids"},
	} {
		t.Run(name, func(t *testing.T) { assertFieldError(t, f.c.Do("POST", f.appsPath(), tc.body), tc.field) })
	}
	assert.Empty(t, f.list(t, f.appsPath()))
}

// Scenario 3
func TestApplication_PersonInSeveral(t *testing.T) {
	f := newFamily(t)
	a, b := f.newApp("A", f.emily), f.newApp("B", f.emily, f.sofi)
	assert.Len(t, f.app(a)["applicants"], 1)
	assert.Len(t, f.app(b)["applicants"], 2)
}

// Scenario 4
func TestApplication_ArchivedCase(t *testing.T) {
	f := newSignedFamily(t)
	v := version(t, f.app(f.app1))
	f.archive(t, f.id)

	for _, w := range []struct {
		method, path string
		body         any
	}{
		{"POST", f.appsPath(), map[string]any{"name": "x", "venue_type": "court"}},
		{"PATCH", f.appPath(f.app1), map[string]any{"name": "x"}},
		{"DELETE", f.appPath(f.app1), nil},
		{"POST", f.appPath(f.app1) + "/sign-off", map[string]any{"version": v}},
		{"POST", f.appPath(f.app1) + "/withdraw-sign-off", map[string]any{"version": v}},
	} {
		rec := f.c.DoV(w.method, w.path, w.body)
		assertConflict(t, rec, w.method+" "+w.path)
	}
	f.assertStatus(f.app1, "ready_for_submission", 3, 3)
}

// Scenario 5
func TestApplication_DeleteRemovesSignOffs(t *testing.T) {
	f := newSignedFamily(t)
	f.trash(t, f.appPath(f.app1))
	var left int
	require.NoError(t, f.db.QueryRow(`SELECT COUNT(*) FROM application_sign_offs`).Scan(&left))
	assert.Zero(t, left)
}

func TestApplication_CaseWithApplicationsPermanentlyDeleted(t *testing.T) {
	f := newSignedFamily(t)
	f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{f.app1}})
	f.trash(t, casePath(f.id))
	f.permanentlyDelete(t, casePath(f.id))
}

// ---------------------------------------------------------------------------
// An application's documents
// ---------------------------------------------------------------------------

// Scenarios 6, 7 and 10
func TestApplication_DocumentsFollowTheApplicantsLines(t *testing.T) {
	f := newFamily(t)
	docs := map[string]string{}
	for _, p := range []string{f.giuseppe, f.lucia, f.anna, f.emily, f.sofi} {
		docs[p] = f.createDocument(t, f.id, p, "")
	}
	for _, applicant := range []string{f.emily, f.sofi} {
		f.newLine(applicant, f.giuseppe)
		f.newLine(applicant, f.lucia)
	}
	one, both := f.newApp("Emily", f.emily), f.newApp("Both", f.emily, f.sofi)
	assert.Empty(t, f.docIDs(one), "no root ancestor chosen yet")

	f.pursue(f.giuseppe)
	assert.Equal(t, []string{docs[f.giuseppe], docs[f.anna], docs[f.emily]}, f.docIDs(one))
	assert.Equal(t, []string{docs[f.giuseppe], docs[f.anna], docs[f.emily], docs[f.sofi]}, f.docIDs(both), "shared documents count once")

	f.pursue(f.lucia)
	assert.Equal(t, []string{docs[f.lucia], docs[f.anna], docs[f.emily]}, f.docIDs(one))
}

// Scenario 8
func TestApplication_SharedMarriageDocuments(t *testing.T) {
	f := newFamily(t)
	marriage := f.c.MustCreate(t, casePath(f.id)+"/life-events",
		map[string]any{"person_id": f.giuseppe, "spouse_person_id": f.lucia, "event_type": "marriage"})
	doc := f.createDocument(t, f.id, f.giuseppe, marriage)
	annaDoc := f.createDocument(t, f.id, f.anna, "")
	f.newLine(f.emily, f.giuseppe)
	f.newLine(f.emily, f.lucia)
	app := f.newApp("A", f.emily)

	for _, root := range []string{f.giuseppe, f.lucia} {
		f.pursue(root)
		assert.Equal(t, []string{doc, annaDoc}, f.docIDs(app))
	}
	f.patch(casePath(f.id)+"/life-events/"+marriage, map[string]any{"spouse_person_id": nil})
	assert.Equal(t, []string{annaDoc}, f.docIDs(app), "Lucia is no longer in the marriage")
}

// Scenario 9
func TestApplication_LeavesOutDocumentsOutsideThePacket(t *testing.T) {
	f := newReadyFamily(t)
	f.trash(t, f.docPath(f.emilyDoc))
	f.patch(f.docPath(f.annaDoc), map[string]any{"for_submission": false})
	assert.Equal(t, []string{f.giuseppeDoc}, f.docIDs(f.app1))
	f.patch(f.docPath(f.giuseppeDoc), map[string]any{"official_copy_status_id": f.statusID(t, "official_copy", "Not Required")})
	assert.Empty(t, f.docIDs(f.app1))
}

// Scenario 11
func TestApplication_PacketOrder(t *testing.T) {
	f := newFamily(t)
	event := func(person, kind, date string) string {
		body := map[string]any{"person_id": person, "event_type": kind}
		if date != "" {
			body["event_date"] = map[string]any{"value": date, "qualifier": "exact"}
		}
		return f.c.MustCreate(t, casePath(f.id)+"/life-events", body)
	}
	emily := f.createDocument(t, f.id, f.emily, "")
	loose := f.createDocument(t, f.id, f.giuseppe, "")
	undated := f.createDocument(t, f.id, f.giuseppe, event(f.giuseppe, "naturalization", ""))
	death := f.createDocument(t, f.id, f.giuseppe, event(f.giuseppe, "death", "1960-01-02"))
	birth := f.createDocument(t, f.id, f.giuseppe, event(f.giuseppe, "birth", "1890"))
	shared := f.c.MustCreate(t, casePath(f.id)+"/life-events", map[string]any{
		"person_id": f.lucia, "spouse_person_id": f.giuseppe, "event_type": "marriage",
		"event_date": map[string]any{"value": "1920-05", "qualifier": "exact"}})
	marriage := f.createDocument(t, f.id, f.lucia, shared)
	anna := f.createDocument(t, f.id, f.anna, "")
	f.newLine(f.emily, f.giuseppe)
	f.pursue(f.giuseppe)

	assert.Equal(t, []string{birth, marriage, death, loose, undated, anna, emily}, f.docIDs(f.newApp("A", f.emily)))
}

// ---------------------------------------------------------------------------
// Copies, and limiting a document to applications
// ---------------------------------------------------------------------------

// siblings has Emily applying in Chicago and Sofia in Boston.
func siblings(t *testing.T) (f *readyFamily, chicago, boston string) {
	t.Helper()
	f = newReadyFamily(t)
	f.newLine(f.sofi, f.giuseppe)
	return f, f.app1, f.newApp("Second", f.sofi)
}

// Scenarios 12, 13 and 15
func TestDocument_CopiesAndLimit(t *testing.T) {
	f, chicago, boston := siblings(t)
	assert.Equal(t, []string{chicago, boston}, f.copies(f.annaDoc))
	assert.Equal(t, []string{chicago}, f.copies(f.emilyDoc))
	assert.Empty(t, f.copies(f.createDocument(t, f.id, f.lucia, "")), "on nobody's path")

	limited := f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{boston}})
	assert.Equal(t, anys(boston), limited["limited_to_application_ids"])
	assert.Equal(t, 1.0, limited["copies_required"])
	assert.Equal(t, []testhelpers.Change{{Field: "limited_to_application_ids", From: anys(), To: anys(boston)}},
		f.lastEntry(t, f.id, "document", f.annaDoc).Changes)
	assert.NotContains(t, f.docIDs(chicago), f.annaDoc)
	assert.Contains(t, f.docIDs(boston), f.annaDoc)

	f.patch(f.docPath(f.annaDoc), map[string]any{"title": "Renamed"})
	assert.Equal(t, []string{boston}, f.copies(f.annaDoc), "left out, so left alone")

	f.patch(f.docPath(f.emilyDoc), map[string]any{"limited_to_application_ids": []string{boston}})
	assert.Empty(t, f.copies(f.emilyDoc), "Boston does not need Emily's document")

	f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{}})
	assert.Equal(t, []string{chicago, boston}, f.copies(f.annaDoc))
}

// Scenario 14
func TestDocument_SeparateCopiesProgressSeparately(t *testing.T) {
	f, chicago, boston := siblings(t)
	f.readyDoc(f.sofi)
	f.patch(f.docPath(f.giuseppeDoc), map[string]any{"limited_to_application_ids": []string{chicago}})
	second := f.c.MustCreate(t, casePath(f.id)+"/documents", map[string]any{
		"person_id": f.giuseppe, "document_type": "birth_certificate", "title": "Second copy",
		"limited_to_application_ids": []string{boston},
	})

	f.assertStatus(chicago, "ready_for_review", 3, 3)
	f.assertStatus(boston, "preparing", 2, 3)
	f.finish(second)
	f.assertStatus(boston, "ready_for_review", 3, 3)
}

// Scenario 16
func TestDocument_LimitToApplicationElsewhere_Refused(t *testing.T) {
	f := newReadyFamily(t)
	other := f.c.MustCreate(t, casePath(f.createCase(t))+"/applications", map[string]any{"name": "x", "venue_type": "court"})
	for _, id := range []string{other, missingID, "x"} {
		assertFieldError(t, f.c.DoV("PATCH", f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{id}}), "limited_to_application_ids")
		assertFieldError(t, f.c.Do("POST", casePath(f.id)+"/documents", map[string]any{
			"person_id": f.anna, "document_type": "other", "title": "x", "limited_to_application_ids": []string{id},
		}), "limited_to_application_ids")
	}
	assert.Equal(t, []string{f.app1}, f.copies(f.annaDoc))
	assert.Len(t, f.list(t, casePath(f.id)+"/documents"), 3)
}

// Scenario 17
func TestApplication_DeleteFreesItsDocuments(t *testing.T) {
	f, chicago, boston := siblings(t)
	f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{chicago}})
	third := f.newApp("Third", f.emily)
	f.patch(f.docPath(f.giuseppeDoc), map[string]any{"limited_to_application_ids": []string{chicago, boston}})
	before := version(t, f.get(t, f.id, "documents", f.annaDoc))

	f.trash(t, f.appPath(chicago))

	assert.Equal(t, []string{boston, third}, f.copies(f.annaDoc), "for every application that needs it")
	assert.Equal(t, []string{boston}, f.copies(f.giuseppeDoc), "still limited to the other")
	assert.Greater(t, version(t, f.get(t, f.id, "documents", f.annaDoc)), before)
	assert.Equal(t, []testhelpers.Change{{Field: "limited_to_application_ids", From: anys(chicago), To: anys()}},
		f.lastEntry(t, f.id, "document", f.annaDoc).Changes)
}

// ---------------------------------------------------------------------------
// Status
// ---------------------------------------------------------------------------

// Scenarios 18 and 20
func TestApplication_Status(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	f.pursue(f.giuseppe)
	app, empty := f.newApp("A", f.emily), f.newApp("Nobody")
	f.assertStatus(empty, "preparing", 0, 0)
	f.assertStatus(app, "preparing", 0, 0, "no documents")

	f.readyDoc(f.anna)
	doc := f.createDocument(t, f.id, f.emily, "")
	f.assertStatus(app, "preparing", 1, 2)
	f.finish(doc)
	f.patch(f.line(line), map[string]any{"status": "ineligible"})
	f.assertStatus(app, "ready_for_review", 2, 2)
	claim := f.app(app)["applicants"].([]any)[0].(map[string]any)["claim_line"].(map[string]any)
	assert.Equal(t, "ineligible", claim["status"])
	assert.Equal(t, line, claim["id"])
}

// Scenario 19
func TestApplication_ApplicantWithoutPursuedLine(t *testing.T) {
	f := newReadyFamily(t)
	f.assertStatus(f.app1, "ready_for_review", 3, 3)
	f.patch(f.appPath(f.app1), map[string]any{"applicant_person_ids": []string{f.emily, f.sofi}})
	f.assertStatus(f.app1, "preparing", 3, 3)
	for _, p := range f.app(f.app1)["applicants"].([]any) {
		p := p.(map[string]any)
		assert.Equal(t, p["person_id"] == f.sofi, p["claim_line"] == nil, p["name"])
	}
}

// ---------------------------------------------------------------------------
// Sign-off
// ---------------------------------------------------------------------------

// Scenarios 21 and 23
func TestSignOff_RecordedAndWithdrawn(t *testing.T) {
	f := newReadyFamily(t)
	assert.Nil(t, f.app(f.app1)["sign_off"])

	signed := f.ok(f.signOff(f.app1, "  Looks good "))
	assert.Equal(t, "ready_for_submission", signed["status"])
	so := signed["sign_off"].(map[string]any)
	assert.Equal(t, map[string]any{"id": f.c.UserID, "name": "Test User"}, so["signed_off_by"])
	assert.Equal(t, "Looks good", so["note"])
	assert.NotEmpty(t, so["signed_off_at"])
	assert.Nil(t, so["ended_at"])
	assert.Equal(t, "signed_off", f.lastEntry(t, f.id, "application", f.app1).Action)
	assertConflict(t, f.signOff(f.app1, nil), "signed off already")

	stale := f.c.Do("POST", f.appPath(f.app1)+"/withdraw-sign-off", map[string]any{"version": 1})
	assert.Equal(t, http.StatusConflict, stale.Code)
	withdrawn := f.ok(f.c.Do("POST", f.appPath(f.app1)+"/withdraw-sign-off", map[string]any{"version": version(t, signed)}))
	assert.Equal(t, "ready_for_review", withdrawn["status"])
	so = withdrawn["sign_off"].(map[string]any)
	assert.Equal(t, f.c.UserID, so["ended_by"].(map[string]any)["id"])
	assert.Equal(t, []any{map[string]any{"code": "withdrawn"}}, so["end_reasons"])
	assert.Equal(t, "sign_off_withdrawn", f.lastEntry(t, f.id, "application", f.app1).Action)
	assertConflict(t, f.c.Do("POST", f.appPath(f.app1)+"/withdraw-sign-off", map[string]any{"version": version(t, withdrawn)}), "nothing to withdraw")

	f.ok(f.signOff(f.app1, nil))
	f.assertStatus(f.app1, "ready_for_submission", 3, 3)

	f.createDocument(t, f.id, f.emily, "")
	assertConflict(t, f.signOff(f.app1, "x"), "preparing")
}

// Scenario 22
func TestSignOff_LineNotEligible_NeedsANote(t *testing.T) {
	for _, status := range []string{"ineligible", "researching", "paused", "not_yet_researched"} {
		t.Run(status, func(t *testing.T) {
			f := newReadyFamily(t)
			f.patch(f.family.line(f.line), map[string]any{"status": status})
			for _, note := range []any{nil, "", "  "} {
				rec := f.signOff(f.app1, note)
				assert.Contains(t, rec.Body.String(), "Emily Rossi")
				assertFieldError(t, rec, "note")
			}
			f.assertStatus(f.app1, "ready_for_review", 3, 3)
			assert.Equal(t, "ready_for_submission", f.ok(f.signOff(f.app1, "Awaiting ruling"))["status"])
		})
	}
}

// Scenarios 24, 25 and 26
func TestSignOff_LapsesWhenWhatWasReviewedChanges(t *testing.T) {
	type change struct {
		do     func(f *readyFamily)
		undo   func(f *readyFamily)
		reason string
	}
	untrash := func(path func(f *readyFamily) string) func(f *readyFamily) {
		return func(f *readyFamily) { f.restore(path(f)) }
	}
	for name, c := range map[string]change{
		"document unfinished": {
			func(f *readyFamily) {
				f.patch(f.docPath(f.annaDoc), map[string]any{"apostille_status_id": f.statusID(f.t, "apostille", "Sent")})
			}, func(f *readyFamily) { f.finish(f.annaDoc) }, "document_not_ready"},
		"details unchecked": {
			func(f *readyFamily) { f.patch(f.docPath(f.annaDoc), map[string]any{"details_checked": false}) },
			func(f *readyFamily) { f.finish(f.annaDoc) }, "document_not_ready"},
		"document added": {
			func(f *readyFamily) { f.createDocument(f.t, f.id, f.anna, "") }, nil, "document_added"},
		"document trashed": {
			func(f *readyFamily) { f.trash(f.t, f.docPath(f.annaDoc)) },
			untrash(func(f *readyFamily) string { return f.docPath(f.annaDoc) }), "document_removed"},
		"document not for submission": {
			func(f *readyFamily) { f.patch(f.docPath(f.annaDoc), map[string]any{"for_submission": false}) },
			func(f *readyFamily) { f.patch(f.docPath(f.annaDoc), map[string]any{"for_submission": true}) }, "document_removed"},
		"document moved": {
			func(f *readyFamily) { f.patch(f.docPath(f.annaDoc), map[string]any{"person_id": f.lucia}) },
			func(f *readyFamily) { f.patch(f.docPath(f.annaDoc), map[string]any{"person_id": f.anna}) }, "document_removed"},
		"document limited elsewhere": {
			func(f *readyFamily) {
				f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{f.newApp("Other")}})
			}, func(f *readyFamily) {
				f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{}})
			}, "document_removed"},
		"applicant added": {
			func(f *readyFamily) {
				f.patch(f.appPath(f.app1), map[string]any{"applicant_person_ids": []string{f.emily, f.sofi}})
			}, func(f *readyFamily) {
				f.patch(f.appPath(f.app1), map[string]any{"applicant_person_ids": []string{f.emily}})
			}, "applicant_added"},
		"applicant removed": {
			func(f *readyFamily) { f.patch(f.appPath(f.app1), map[string]any{"applicant_person_ids": []string{}}) },
			func(f *readyFamily) {
				f.patch(f.appPath(f.app1), map[string]any{"applicant_person_ids": []string{f.emily}})
			}, "applicant_removed"},
		"root ancestor changed": {
			func(f *readyFamily) { f.pursue(nil) }, func(f *readyFamily) { f.pursue(f.giuseppe) }, "claim_line_changed"},
		"line trashed": {
			func(f *readyFamily) { f.trash(f.t, f.family.line(f.line)) },
			func(f *readyFamily) { f.restore(f.family.line(f.line)); f.pursue(f.giuseppe) }, "claim_line_changed"},
		"line hidden": {
			func(f *readyFamily) { f.trash(f.t, f.person(f.anna)) },
			func(f *readyFamily) { f.restore(f.person(f.anna)); f.pursue(f.giuseppe) }, "claim_line_changed"},
		"line ineligible": {
			func(f *readyFamily) { f.patch(f.family.line(f.line), map[string]any{"status": "ineligible"}) },
			func(f *readyFamily) { f.patch(f.family.line(f.line), map[string]any{"status": "eligible"}) }, "claim_line_status"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSignedFamily(t)
			c.do(f)
			a := f.app(f.app1)
			assert.NotEqual(t, "ready_for_submission", a["status"])
			so := a["sign_off"].(map[string]any)
			assert.NotNil(t, so["ended_at"])
			assert.Equal(t, f.c.UserID, so["ended_by"].(map[string]any)["id"])
			reasons := so["end_reasons"].([]any)
			require.Len(t, reasons, 1)
			assert.Equal(t, c.reason, reasons[0].(map[string]any)["code"])
			assert.NotEmpty(t, reasons[0].(map[string]any)["name"])
			assert.Contains(t, f.entriesFor(t, f.id, "application", f.app1), "sign_off_lapsed")

			if c.undo != nil {
				c.undo(f)
				f.assertStatus(f.app1, "ready_for_review", 3, 3, "undoing the change does not sign off again")
			}
		})
	}
}

func TestSignOff_LapsesWithLifeEventAndOtherApplication(t *testing.T) {
	t.Run("life event trashed", func(t *testing.T) {
		f := newReadyFamily(t)
		ev := f.createLifeEvent(t, f.id, f.anna)
		f.patch(f.docPath(f.annaDoc), map[string]any{"life_event_id": ev})
		f.ok(f.signOff(f.app1, nil))
		f.trash(t, casePath(f.id)+"/life-events/"+ev)
		f.assertStatus(f.app1, "ready_for_review", 2, 2)
	})
	t.Run("life event moved", func(t *testing.T) {
		f := newReadyFamily(t)
		ev := f.createLifeEvent(t, f.id, f.anna)
		f.patch(f.docPath(f.annaDoc), map[string]any{"life_event_id": ev})
		f.ok(f.signOff(f.app1, nil))
		f.patch(casePath(f.id)+"/life-events/"+ev, map[string]any{"person_id": f.lucia})
		f.assertStatus(f.app1, "ready_for_review", 2, 2)
	})
	t.Run("document freed by deleting another application", func(t *testing.T) {
		f, chicago, boston := siblings(t)
		f.patch(f.docPath(f.annaDoc), map[string]any{"limited_to_application_ids": []string{boston}})
		f.ok(f.signOff(chicago, nil))
		f.trash(t, f.appPath(boston))
		f.assertStatus(chicago, "ready_for_review", 3, 3)
	})
}

// Scenario 25
func TestSignOff_LapseNotLogged_ChangeNotSaved(t *testing.T) {
	f := newSignedFamily(t)
	testhelpers.FailActivityLogWrites(t, f.db)
	assert.Equal(t, http.StatusInternalServerError, f.c.DoV("PATCH", f.docPath(f.annaDoc), map[string]any{"details_checked": false}).Code)
	f.assertStatus(f.app1, "ready_for_submission", 3, 3)
}

// Scenario 27
func TestSignOff_SurvivesUnrelatedChanges(t *testing.T) {
	f := newReadyFamily(t)
	line := f.family.line(f.line)
	f.patch(line, map[string]any{"status": "ineligible"})
	f.ok(f.signOff(f.app1, "Awaiting ruling"))

	f.patch(f.appPath(f.app1), map[string]any{"name": "Naples", "venue_type": "comune", "venue": "Naples", "notes": "x"})
	f.patch(f.docPath(f.annaDoc), map[string]any{"notes": "x", "title": "Renamed"})
	f.patch(f.person(f.anna), map[string]any{"last_name": "Bianchi"})
	f.createDocument(t, f.id, f.lucia, "")
	f.patch(line, map[string]any{"notes": "x"})
	f.patch(line, map[string]any{"status": "eligible"})
	f.assertStatus(f.app1, "ready_for_submission", 3, 3)
	assert.Equal(t, "Awaiting ruling", f.app(f.app1)["sign_off"].(map[string]any)["note"])

	f.patch(line, map[string]any{"status": "ineligible"})
	f.assertStatus(f.app1, "ready_for_review", 3, 3, "it became eligible after the sign-off, then lost it")
}

// Scenario 28
func TestSignOff_WhileADocumentChanges(t *testing.T) {
	f := newReadyFamily(t)
	for range 8 {
		doc := version(t, f.get(t, f.id, "documents", f.annaDoc))
		app := version(t, f.app(f.app1))
		tx := f.begin(t)
		_, err := tx.Exec(`SELECT id FROM cases WHERE id = $1 FOR UPDATE`, f.id)
		require.NoError(t, err)
		sign := f.inBackground("POST", f.appPath(f.app1)+"/sign-off", map[string]any{"version": app})
		edit := f.inBackground("PATCH", f.docPath(f.annaDoc), map[string]any{"version": doc, "details_checked": false})
		waitForBlockedQuery(t, f.env)
		require.NoError(t, tx.Commit())

		signed, edited := await(t, sign), await(t, edit)
		require.Equal(t, http.StatusOK, edited.Code, edited.Body.String())
		assert.Contains(t, []int{http.StatusOK, http.StatusConflict}, signed.Code, signed.Body.String())
		f.assertStatus(f.app1, "preparing", 2, 3)
		f.finish(f.annaDoc)
	}
}

// ---------------------------------------------------------------------------
// Trash
// ---------------------------------------------------------------------------

// Scenarios 29 and 30
func TestApplication_TrashedApplicant(t *testing.T) {
	f := newReadyFamily(t)
	f.newApp("Other", f.emily)
	assert.Equal(t, 2.0, f.impact(t, f.person(f.emily))["applications"])
	assert.Equal(t, 0.0, f.impact(t, f.person(f.anna))["applications"])

	f.trash(t, f.person(f.emily))
	f.assertStatus(f.app1, "preparing", 0, 0)
	applicant := f.app(f.app1)["applicants"].([]any)[0].(map[string]any)
	assert.Equal(t, true, applicant["in_trash"])
	assert.Equal(t, "Emily Rossi", applicant["name"])
	assert.Equal(t, 2.0, f.impact(t, f.person(f.emily))["applications"])

	f.patch(f.appPath(f.app1), map[string]any{"name": "Renamed", "applicant_person_ids": []string{f.emily}}) // already there, so kept
	f.restore(f.person(f.emily))
	f.pursue(f.giuseppe)
	f.assertStatus(f.app1, "ready_for_review", 3, 3)

	f.trash(t, f.person(f.emily))
	before := version(t, f.app(f.app1))
	f.permanentlyDelete(t, f.person(f.emily))
	a := f.app(f.app1)
	assert.Empty(t, a["applicants"])
	assert.Greater(t, version(t, a), before)
	assert.Equal(t, []testhelpers.Change{{Field: "applicant_person_ids", From: anys(f.emily), To: anys()}},
		f.lastEntry(t, f.id, "application", f.app1).Changes)
}
