// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tfior/doc-tracker/internal/testhelpers"
)

// These tests cover case statuses, notes, archiving, and the case list
// (domain model, rule 10). An archived case can be read but not changed.

func casePath(caseID string) string { return "/api/v1/cases/" + caseID }

func (e *env) getCase(t *testing.T, caseID string) map[string]any {
	t.Helper()
	rec := e.c.Do("GET", casePath(caseID), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decode(t, rec)
}

func (e *env) patchCase(t *testing.T, caseID string, body map[string]any) map[string]any {
	t.Helper()
	rec := e.c.DoV("PATCH", casePath(caseID), body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decode(t, rec)
}

func (e *env) archive(t *testing.T, caseID string) map[string]any {
	t.Helper()
	rec := e.c.Do("POST", casePath(caseID)+"/archive", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return decode(t, rec)
}

// titledCase creates a case with a title and status.
func (e *env) titledCase(t *testing.T, title, status string) string {
	t.Helper()
	id := e.c.MustCreate(t, "/api/v1/cases", map[string]any{"title": title})
	if status != "in_progress" {
		e.patchCase(t, id, map[string]any{"status": status})
	}
	return id
}

// ---------------------------------------------------------------------------
// Status and notes
// ---------------------------------------------------------------------------

// Scenario 1
func TestCase_NewCaseDefaults(t *testing.T) {
	e := newEnv(t)

	c := e.getCase(t, e.createCase(t))
	assert.Equal(t, "in_progress", c["status"])
	assert.Nil(t, c["archived_at"])
	assert.Nil(t, c["notes"])

	withNotes := e.c.MustCreate(t, "/api/v1/cases", map[string]any{"title": "Rossi", "notes": "Consulate in Boston"})
	assert.Equal(t, "Consulate in Boston", e.getCase(t, withNotes)["notes"])
}

// Scenario 2
func TestCase_Statuses(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)

	for _, status := range []string{"on_hold", "complete", "in_progress"} {
		assert.Equal(t, status, e.patchCase(t, id, map[string]any{"status": status})["status"])
	}
	for _, status := range []string{"active", "archived", ""} {
		rec := e.c.DoV("PATCH", casePath(id), map[string]any{"status": status})
		require.Equal(t, http.StatusBadRequest, rec.Code, "status %q", status)
		_, errs := fieldErrors(t, rec)
		assert.NotNil(t, errorFor(errs, "status"), "status %q", status)
	}
	assert.Equal(t, "in_progress", e.getCase(t, id)["status"])
}

// Scenario 3
func TestCase_Notes(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)

	assert.Equal(t, "First", e.patchCase(t, id, map[string]any{"notes": "First"})["notes"])
	assert.Equal(t, "Second", e.patchCase(t, id, map[string]any{"notes": "Second"})["notes"])
	assert.Equal(t, "Second", e.patchCase(t, id, map[string]any{"title": "Renamed"})["notes"], "left out, so left alone")
	assert.Nil(t, e.patchCase(t, id, map[string]any{"notes": nil})["notes"])
}

// Scenario 4
func TestCase_StatusAndNotesLogged(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)

	e.patchCase(t, id, map[string]any{"status": "on_hold", "notes": "Waiting"})

	entry := e.lastEntry(t, id, "case", id)
	assert.Equal(t, "updated", entry.Action)
	assert.ElementsMatch(t, []testhelpers.Change{
		{Field: "status", From: "in_progress", To: "on_hold"},
		{Field: "notes", From: nil, To: "Waiting"},
	}, entry.Changes)
}

// ---------------------------------------------------------------------------
// Archive and unarchive
// ---------------------------------------------------------------------------

// Scenarios 5 and 6
func TestArchive_AndUnarchive(t *testing.T) {
	e := newEnv(t)
	id := e.titledCase(t, "Rossi", "on_hold")
	before := e.getCase(t, id)

	archived := e.archive(t, id)
	assert.NotNil(t, archived["archived_at"])
	assert.Equal(t, "on_hold", archived["status"], "archiving keeps the status")
	assert.Greater(t, version(t, archived), version(t, before))
	entry := e.lastEntry(t, id, "case", id)
	assert.Equal(t, "archived", entry.Action)
	assert.Nil(t, entry.Changes)

	rec := e.c.Do("POST", casePath(id)+"/unarchive", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	unarchived := decode(t, rec)
	assert.Nil(t, unarchived["archived_at"])
	assert.Equal(t, "on_hold", unarchived["status"])
	assert.Greater(t, version(t, unarchived), version(t, archived))
	assert.Equal(t, "unarchived", e.lastEntry(t, id, "case", id).Action)

	assert.Equal(t, "Renamed", e.patchCase(t, id, map[string]any{"title": "Renamed"})["title"])
	e.createPerson(t, id, "Giuseppe")
}

// Scenario 7
func TestArchive_AlreadyInThatState_Refused(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)

	assertConflict(t, e.c.Do("POST", casePath(id)+"/unarchive", nil), "unarchive a case that is not archived")
	e.archive(t, id)
	assertConflict(t, e.c.Do("POST", casePath(id)+"/archive", nil), "archive an archived case")
	assert.Equal(t, []string{"created", "archived"}, e.entriesFor(t, id, "case", id))
}

// Scenario 8
func TestArchive_TrashedOrMissingCase_NotFound(t *testing.T) {
	e := newEnv(t)
	trashed := e.createCase(t)
	e.trash(t, casePath(trashed))

	for _, id := range []string{trashed, missingID} {
		for _, action := range []string{"archive", "unarchive"} {
			rec := e.c.Do("POST", casePath(id)+"/"+action, nil)
			assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s", action, id)
		}
	}
}

// Scenario 9
func TestArchive_LogFails_NotArchived(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)
	testhelpers.FailActivityLogWrites(t, e.db)

	assert.Equal(t, http.StatusInternalServerError, e.c.Do("POST", casePath(id)+"/archive", nil).Code)
	assert.Nil(t, e.getCase(t, id)["archived_at"])
}

// ---------------------------------------------------------------------------
// An archived case is read-only
// ---------------------------------------------------------------------------

// fullCase is a case with one visible and one trashed record of each kind, and
// the root ancestor the claim lines need.
type fullCase struct {
	id                                   string
	root, person, event, doc, line       string
	oldPerson, oldEvent, oldDoc, oldLine string
}

func (e *env) newFullCase(t *testing.T) fullCase {
	t.Helper()
	f := fullCase{id: e.createCase(t)}
	p := casePath(f.id)
	f.root, f.oldPerson = e.createPerson(t, f.id, "Giuseppe"), e.createPerson(t, f.id, "Antonio")
	f.person = e.createChild(t, f.id, "Carlo", f.root)
	f.event, f.oldEvent = e.createLifeEvent(t, f.id, f.person), e.createLifeEvent(t, f.id, f.person)
	f.doc, f.oldDoc = e.createDocument(t, f.id, f.person, f.event), e.createDocument(t, f.id, f.person, "")
	f.oldLine = e.createLine(t, f.id, f.person, f.root)
	for _, path := range []string{"/documents/" + f.oldDoc, "/life-events/" + f.oldEvent, "/claim-lines/" + f.oldLine, "/people/" + f.oldPerson} {
		e.trash(t, p+path)
	}
	f.line = e.createLine(t, f.id, f.person, f.root)
	return f
}

// Scenario 10
func TestArchivedCase_CanBeRead(t *testing.T) {
	e := newEnv(t)
	f := e.newFullCase(t)
	p := casePath(f.id)
	e.archive(t, f.id)

	assert.Equal(t, float64(1), e.getCase(t, f.id)["claim_line_summary"].(map[string]any)["total"])
	for list, want := range map[string][]string{"people": {f.root, f.person}, "life-events": {f.event}, "documents": {f.doc}, "claim-lines": {f.line}} {
		assert.ElementsMatch(t, want, ids(e.list(t, p+"/"+list)), list)
	}
	for _, path := range []string{"/people/" + f.person, "/life-events/" + f.event} {
		assert.Equal(t, http.StatusOK, e.c.Do("GET", p+path+"/deletion-impact", nil).Code, path)
	}
	rec := e.c.Do("GET", p+"/trash", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	trash := decode(t, rec)
	for _, kind := range []string{"people", "life_events", "documents", "claim_lines"} {
		assert.Len(t, trash[kind], 1, kind)
	}
}

// Scenario 11
func TestArchivedCase_EveryWriteRefused(t *testing.T) {
	e := newEnv(t)
	f := e.newFullCase(t)
	p := casePath(f.id)
	e.archive(t, f.id)

	writes := []struct {
		method, path string
		body         any
	}{
		{"PATCH", "", map[string]any{"title": "x"}},
		{"PATCH", "", map[string]any{"pursued_root_person_id": f.root}},
		{"DELETE", "", nil},

		{"POST", "/people", map[string]any{"first_name": "x", "last_name": "y"}},
		{"PATCH", "/people/" + f.person, map[string]any{"first_name": "x"}},
		{"PATCH", "/people/" + f.person, map[string]any{"birth_place": "x"}},
		{"DELETE", "/people/" + f.person, nil},

		{"POST", "/life-events", map[string]any{"person_id": f.person, "event_type": "birth"}},
		{"PATCH", "/life-events/" + f.event, map[string]any{"event_place": "x"}},
		{"DELETE", "/life-events/" + f.event, nil},

		{"POST", "/documents", map[string]any{"person_id": f.person, "document_type": "other", "title": "x"}},
		{"POST", "/documents", map[string]any{"person_id": f.person, "life_event_id": f.event, "document_type": "other", "title": "x"}},
		{"PATCH", "/documents/" + f.doc, map[string]any{"title": "x"}},
		{"DELETE", "/documents/" + f.doc, nil},

		{"POST", "/claim-lines", map[string]any{"applicant_person_id": f.person, "root_person_id": f.root}},
		{"PATCH", "/claim-lines/" + f.line, map[string]any{"status": "eligible"}},
		{"DELETE", "/claim-lines/" + f.line, nil},
	}
	for kind, id := range map[string]string{"people": f.oldPerson, "life-events": f.oldEvent, "documents": f.oldDoc, "claim-lines": f.oldLine} {
		path := "/" + kind + "/" + id
		writes = append(writes,
			struct {
				method, path string
				body         any
			}{"POST", path + "/restore", nil},
			struct {
				method, path string
				body         any
			}{"DELETE", path + "/permanent", nil})
	}

	before, logged := e.contents(t, f.id), e.entryCount(t, f.id)
	for _, w := range writes {
		t.Run(w.method+" "+w.path, func(t *testing.T) {
			rec := e.c.DoV(w.method, p+w.path, w.body)
			require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			code, message := errorBody(t, rec)
			assert.Equal(t, "conflict", code)
			assert.Contains(t, message, "archived")
			assert.Contains(t, message, "Unarchive")
		})
	}
	assert.Equal(t, before, e.contents(t, f.id), "a refused write changed something")
	assert.Equal(t, logged, e.entryCount(t, f.id), "a refused write was logged")
}

// contents reads every row of a case, trashed ones included, for comparing
// before and after.
func (e *env) contents(t *testing.T, caseID string) []string {
	t.Helper()
	out := []string{}
	for _, table := range []string{"cases", "people", "life_events", "documents", "claim_lines"} {
		column := "case_id"
		if table == "cases" {
			column = "id"
		}
		rows, err := e.db.Query(fmt.Sprintf(`SELECT row_to_json(x)::text FROM %s x WHERE %s = $1 ORDER BY id`, table, column), caseID)
		require.NoError(t, err)
		for rows.Next() {
			var s string
			require.NoError(t, rows.Scan(&s))
			out = append(out, s)
		}
		require.NoError(t, rows.Err())
		rows.Close()
	}
	return out
}

// Scenario 12
func TestArchive_WaitsForAWriteInProgress(t *testing.T) {
	e := newEnv(t)
	id := e.createCase(t)

	// Hold the lock every write in the case takes.
	tx := e.begin(t)
	_, err := tx.Exec(`SELECT id FROM active_cases WHERE id = $1 FOR SHARE`, id)
	require.NoError(t, err)

	result := e.inBackground("POST", casePath(id)+"/archive", nil)
	waitForBlockedQuery(t, e)
	require.NoError(t, tx.Commit())

	assert.Equal(t, http.StatusOK, await(t, result).Code)
}

// Scenario 12: writes that reach the case while it is being archived.
func TestWrite_WhileCaseIsBeingArchived_Refused(t *testing.T) {
	e := newEnv(t)
	f := e.newFullCase(t)
	for _, w := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/people", map[string]any{"first_name": "x", "last_name": "y"}},
		{"POST", "/documents/" + f.oldDoc + "/restore", nil},
	} {
		t.Run(w.method+" "+w.path, func(t *testing.T) {
			tx := e.begin(t)
			_, err := tx.Exec(`UPDATE cases SET archived_at = NOW() WHERE id = $1`, f.id)
			require.NoError(t, err)

			result := e.inBackground(w.method, casePath(f.id)+w.path, w.body)
			waitForBlockedQuery(t, e)
			require.NoError(t, tx.Commit())

			assertConflict(t, await(t, result), "write to a case archived at the same moment")
			_, err = e.db.Exec(`UPDATE cases SET archived_at = NULL WHERE id = $1`, f.id)
			require.NoError(t, err)
		})
	}
}

func (e *env) begin(t *testing.T) *sql.Tx {
	t.Helper()
	tx, err := e.db.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback() })
	return tx
}

func (e *env) inBackground(method, path string, body any) <-chan *httptest.ResponseRecorder {
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- e.c.Do(method, path, body) }()
	return result
}

func await(t *testing.T, result <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case rec := <-result:
		return rec
	case <-time.After(10 * time.Second):
		t.Fatal("request did not finish")
		return nil
	}
}

// Scenario 13
func TestArchive_LeavesOtherCasesAlone(t *testing.T) {
	e := newEnv(t)
	archived, other := e.createCase(t), e.createCase(t)
	e.archive(t, archived)

	assert.Nil(t, e.getCase(t, other)["archived_at"])
	e.createPerson(t, other, "Giuseppe")
}

// ---------------------------------------------------------------------------
// Case list
// ---------------------------------------------------------------------------

// caseTitles returns the titles GET /cases lists for a query, and its total.
func (e *env) caseTitles(t *testing.T, query url.Values) ([]string, int) {
	t.Helper()
	rec := e.c.Do("GET", "/api/v1/cases?"+query.Encode(), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	body := decode(t, rec)
	titles := []string{}
	for _, it := range body["items"].([]any) {
		titles = append(titles, it.(map[string]any)["title"].(string))
	}
	return titles, int(body["total"].(float64))
}

// Scenarios 14 to 18
func TestCaseList_Filters(t *testing.T) {
	e := newEnv(t)
	e.titledCase(t, "Rossi working", "in_progress")
	e.titledCase(t, "Rossi paused", "on_hold")
	e.titledCase(t, "Bianchi done", "complete")
	e.titledCase(t, "100% Conti_x", "in_progress")
	e.archive(t, e.titledCase(t, "Rossi stored", "complete"))
	e.archive(t, e.titledCase(t, "Greco stored", "on_hold"))
	e.trash(t, casePath(e.titledCase(t, "Rossi trashed", "in_progress")))

	for name, tc := range map[string]struct {
		query url.Values
		want  []string
	}{
		"default":                    {url.Values{}, []string{"Rossi working", "Rossi paused", "Bianchi done", "100% Conti_x"}},
		"archived=false":             {url.Values{"archived": {"false"}}, []string{"Rossi working", "Rossi paused", "Bianchi done", "100% Conti_x"}},
		"archived":                   {url.Values{"archived": {"true"}}, []string{"Rossi stored", "Greco stored"}},
		"status":                     {url.Values{"status": {"in_progress"}}, []string{"Rossi working", "100% Conti_x"}},
		"status of archived":         {url.Values{"status": {"on_hold"}, "archived": {"true"}}, []string{"Greco stored"}},
		"title, any case, any part":  {url.Values{"q": {" rOSS "}}, []string{"Rossi working", "Rossi paused"}},
		"title with percent":         {url.Values{"q": {"%"}}, []string{"100% Conti_x"}},
		"title with underscore":      {url.Values{"q": {"_"}}, []string{"100% Conti_x"}},
		"blank title search":         {url.Values{"q": {"  "}}, []string{"Rossi working", "Rossi paused", "Bianchi done", "100% Conti_x"}},
		"title and status":           {url.Values{"q": {"rossi"}, "status": {"on_hold"}}, []string{"Rossi paused"}},
		"title, status and archived": {url.Values{"q": {"rossi"}, "status": {"complete"}, "archived": {"true"}}, []string{"Rossi stored"}},
		"nothing matches":            {url.Values{"q": {"Verdi"}}, []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			titles, total := e.caseTitles(t, tc.query)
			assert.ElementsMatch(t, tc.want, titles)
			assert.Equal(t, len(tc.want), total)
		})
	}

	t.Run("paging follows the filter", func(t *testing.T) {
		seen := []string{}
		for _, page := range []string{"1", "2"} {
			titles, total := e.caseTitles(t, url.Values{"q": {"rossi"}, "per_page": {"1"}, "page": {page}})
			assert.Len(t, titles, 1)
			assert.Equal(t, 2, total)
			seen = append(seen, titles...)
		}
		assert.ElementsMatch(t, []string{"Rossi working", "Rossi paused"}, seen)
	})

	for _, query := range []string{"status=active", "status=archived", "status=x", "archived=yes"} {
		t.Run(query+" refused", func(t *testing.T) {
			rec := e.c.Do("GET", "/api/v1/cases?"+query, nil)
			require.Equal(t, http.StatusBadRequest, rec.Code)
			code, _ := errorBody(t, rec)
			assert.Equal(t, "invalid_input", code)
		})
	}
}

// Scenario 19
func TestGlobalTrash_LeavesOutArchivedCases(t *testing.T) {
	e := newEnv(t)
	f := e.newFullCase(t)
	counts := func() map[string]int {
		rec := e.c.Do("GET", "/api/v1/trash", nil)
		require.Equal(t, http.StatusOK, rec.Code)
		trash, out := decode(t, rec), map[string]int{}
		for _, kind := range []string{"people", "life_events", "documents", "claim_lines"} {
			out[kind] = len(trash[kind].([]any))
		}
		return out
	}

	assert.Equal(t, map[string]int{"people": 1, "life_events": 1, "documents": 1, "claim_lines": 1}, counts())
	e.archive(t, f.id)
	assert.Equal(t, map[string]int{"people": 0, "life_events": 0, "documents": 0, "claim_lines": 0}, counts())
}
