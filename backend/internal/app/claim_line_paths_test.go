// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tfior/doc-tracker/internal/testhelpers"
)

// These tests cover claim lines' applicants and paths, and the root ancestor a
// case pursues (domain model, rules 8 to 14).

// family is a case with two grandparents, their child, and two grandchildren.
type family struct {
	*env
	t                                  *testing.T
	id                                 string
	giuseppe, lucia, anna, emily, sofi string
}

func newFamily(t *testing.T) *family {
	t.Helper()
	e := newEnv(t)
	f := &family{env: e, t: t, id: e.createCase(t)}
	f.giuseppe, f.lucia = e.createPerson(t, f.id, "Giuseppe"), e.createPerson(t, f.id, "Lucia")
	f.anna = e.createChild(t, f.id, "Anna", f.giuseppe, f.lucia)
	f.emily, f.sofi = e.createChild(t, f.id, "Emily", f.anna), e.createChild(t, f.id, "Sofia", f.anna)
	return f
}

func (f *family) person(id string) string { return casePath(f.id) + "/people/" + id }
func (f *family) line(id string) string   { return casePath(f.id) + "/claim-lines/" + id }

func (f *family) tryLine(applicant, root string, path ...string) *httptest.ResponseRecorder {
	body := map[string]any{"applicant_person_id": applicant, "root_person_id": root}
	if path != nil {
		body["path"] = path
	}
	return f.c.Do("POST", casePath(f.id)+"/claim-lines", body)
}

func (f *family) newLine(applicant, root string) string {
	f.t.Helper()
	return f.createLine(f.t, f.id, applicant, root)
}

func (f *family) pursue(root any) map[string]any {
	f.t.Helper()
	return f.patchCase(f.t, f.id, map[string]any{"pursued_root_person_id": root})
}

func (f *family) pursuedRoot() any {
	f.t.Helper()
	return f.getCase(f.t, f.id)["pursued_root_person_id"]
}

// pursuedLines returns the IDs of the visible claim lines that say they are pursued.
func (f *family) pursuedLines() []string {
	f.t.Helper()
	out := []string{}
	for _, l := range f.list(f.t, casePath(f.id)+"/claim-lines") {
		if l["pursued"].(bool) {
			out = append(out, l["id"].(string))
		}
	}
	return out
}

func (f *family) setParents(child string, parents ...string) *httptest.ResponseRecorder {
	f.t.Helper()
	if parents == nil {
		parents = []string{}
	}
	return f.c.DoV("PATCH", f.person(child), map[string]any{"parent_ids": parents})
}

func (f *family) restore(path string) {
	f.t.Helper()
	rec := f.c.Do("POST", path+"/restore", nil)
	require.Equal(f.t, http.StatusNoContent, rec.Code, rec.Body.String())
}

func anys(ids ...string) []any {
	out := []any{}
	for _, id := range ids {
		out = append(out, id)
	}
	return out
}

func assertFieldError(t *testing.T, rec *httptest.ResponseRecorder, field string) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	_, errs := fieldErrors(t, rec)
	assert.NotNil(t, errorFor(errs, field), "no error for %s: %v", field, errs)
}

// ---------------------------------------------------------------------------
// Creating a claim line
// ---------------------------------------------------------------------------

// Scenario 1
func TestClaimLine_OnlyPathIsFound(t *testing.T) {
	f := newFamily(t)

	rec := f.tryLine(f.emily, f.giuseppe)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	created := decode(t, rec)
	assert.Equal(t, anys(f.giuseppe, f.anna, f.emily), created["path"], "from the root ancestor to the applicant")
	assert.Equal(t, f.emily, created["applicant_person_id"])
	assert.Equal(t, f.giuseppe, created["root_person_id"])
	assert.Equal(t, false, created["pursued"])

	assert.Equal(t, created["path"], f.get(t, f.id, "claim-lines", created["id"].(string))["path"])
}

// Scenarios 2 and 3: Emily's parents are first cousins, so two paths lead to
// Giuseppe.
func TestClaimLine_SeveralPaths_OneMustBeChosen(t *testing.T) {
	f := newFamily(t)
	marco := f.createChild(t, f.id, "Marco", f.giuseppe)
	require.Equal(t, http.StatusOK, f.setParents(f.emily, f.anna, marco).Code)
	viaAnna := []string{f.giuseppe, f.anna, f.emily}
	viaMarco := []string{f.giuseppe, marco, f.emily}

	rec := f.tryLine(f.emily, f.giuseppe)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	var body struct {
		Error struct {
			Code, Message string
			Paths         [][]string
		}
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	assert.Equal(t, "path_required", body.Error.Code)
	assert.NotEmpty(t, body.Error.Message)
	assert.ElementsMatch(t, [][]string{viaAnna, viaMarco}, body.Error.Paths)
	assert.Empty(t, f.list(t, casePath(f.id)+"/claim-lines"), "a refused line was saved")

	for name, path := range map[string][]string{
		"empty":            {},
		"not linked":       {f.giuseppe, f.sofi, f.emily},
		"wrong order":      {f.emily, f.anna, f.giuseppe},
		"to someone else":  {f.lucia, f.anna, f.emily},
		"stops part way":   {f.giuseppe, f.anna},
		"malformed":        {"x"},
		"someone unknown":  {f.giuseppe, missingID, f.emily},
		"longer than real": {f.giuseppe, f.anna, f.emily, f.emily},
	} {
		t.Run(name, func(t *testing.T) { assertFieldError(t, f.tryLine(f.emily, f.giuseppe, path...), "path") })
	}

	upper := []string{}
	for _, id := range viaMarco {
		upper = append(upper, strings.ToUpper(id))
	}
	rec = f.tryLine(f.emily, f.giuseppe, upper...)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, anys(viaMarco...), decode(t, rec)["path"])
}

// Scenario 4
func TestClaimLine_NoPathOrSamePerson_Refused(t *testing.T) {
	f := newFamily(t)

	assertConflict(t, f.tryLine(f.giuseppe, f.emily), "an ancestor claiming through a descendant")
	assertConflict(t, f.tryLine(f.emily, f.sofi), "a sibling")
	assertFieldError(t, f.tryLine(f.emily, f.emily), "root_person_id")
	assertFieldError(t, f.tryLine(f.emily, strings.ToUpper(f.emily)), "root_person_id")
	assertFieldError(t, f.tryLine("", f.giuseppe), "applicant_person_id")
	assert.Empty(t, f.list(t, casePath(f.id)+"/claim-lines"))
}

// Scenario 5
func TestClaimLine_TrashedPeopleNotUsedForPath(t *testing.T) {
	f := newFamily(t)
	marco := f.createChild(t, f.id, "Marco", f.giuseppe)
	require.Equal(t, http.StatusOK, f.setParents(f.emily, f.anna, marco).Code)
	f.trash(t, f.person(f.anna))

	rec := f.tryLine(f.emily, f.giuseppe)
	require.Equal(t, http.StatusCreated, rec.Code, "only the path through Marco is left: %s", rec.Body.String())
	assert.Equal(t, anys(f.giuseppe, marco, f.emily), decode(t, rec)["path"])
	assertConflict(t, f.tryLine(f.sofi, f.giuseppe), "the only path goes through a trashed person")
}

// Scenario 6
func TestClaimLine_SecondForSamePair_Refused(t *testing.T) {
	f := newFamily(t)
	first := f.newLine(f.emily, f.giuseppe)

	assertConflict(t, f.tryLine(f.emily, f.giuseppe), "a second line for the same pair")

	marco := f.createChild(t, f.id, "Marco", f.giuseppe)
	require.Equal(t, http.StatusOK, f.setParents(f.emily, f.anna, marco).Code)
	f.trash(t, f.person(f.anna)) // hides the first line
	rec := f.tryLine(f.emily, f.giuseppe)
	require.Equal(t, http.StatusConflict, rec.Code)
	_, message := errorBody(t, rec)
	assert.Contains(t, message, "hidden")
	f.restore(f.person(f.anna))

	f.trash(t, f.line(first))
	rec = f.tryLine(f.emily, f.giuseppe, f.giuseppe, marco, f.emily)
	assert.Equal(t, http.StatusCreated, rec.Code, "a trashed line does not count: %s", rec.Body.String())
}

// Scenario 7
func TestClaimLine_SiblingsAndSeveralAncestors(t *testing.T) {
	f := newFamily(t)

	lines := []string{
		f.newLine(f.emily, f.giuseppe), f.newLine(f.emily, f.lucia), f.newLine(f.emily, f.anna),
		f.newLine(f.sofi, f.giuseppe),
	}
	assert.ElementsMatch(t, lines, ids(f.list(t, casePath(f.id)+"/claim-lines")))
}

// Scenario 8
func TestClaimLine_ApplicantRootAndPathCannotChange(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	before := f.get(t, f.id, "claim-lines", line)

	for field, value := range map[string]any{
		"applicant_person_id": f.sofi, "root_person_id": f.lucia, "path": []string{f.lucia, f.anna, f.emily}, "pursued": true,
	} {
		assertFieldError(t, f.c.DoV("PATCH", f.line(line), map[string]any{field: value}), field)
	}
	assert.Equal(t, before, f.get(t, f.id, "claim-lines", line))
}

// ---------------------------------------------------------------------------
// The root ancestor a case pursues
// ---------------------------------------------------------------------------

// Scenarios 9, 11, 13, 14 and 16
func TestPursuedRoot_SetChangedAndCleared(t *testing.T) {
	f := newFamily(t)
	emilyG, sofiG := f.newLine(f.emily, f.giuseppe), f.newLine(f.sofi, f.giuseppe)
	emilyL := f.newLine(f.emily, f.lucia)
	require.Equal(t, http.StatusOK, f.c.DoV("PATCH", f.line(emilyG), map[string]any{"status": "ineligible", "notes": "x"}).Code)
	before := f.list(t, casePath(f.id)+"/claim-lines")
	assert.Nil(t, f.pursuedRoot())
	assert.Empty(t, f.pursuedLines())

	steps := []struct {
		root any
		want []string
	}{
		{f.giuseppe, []string{emilyG, sofiG}},
		{f.lucia, []string{emilyL}},
		{nil, []string{}},
	}
	var from any
	for _, step := range steps {
		assert.Equal(t, step.root, f.pursue(step.root)["pursued_root_person_id"])
		assert.ElementsMatch(t, step.want, f.pursuedLines())
		entry := f.lastEntry(t, f.id, "case", f.id)
		assert.Equal(t, "updated", entry.Action)
		assert.Equal(t, []testhelpers.Change{{Field: "pursued_root_person_id", From: from, To: step.root}}, entry.Changes)
		from = step.root
	}
	assert.Equal(t, before, f.list(t, casePath(f.id)+"/claim-lines"), "no line itself changes")
}

// Scenario 10
func TestPursuedRoot_NeedsAVisibleLine(t *testing.T) {
	f := newFamily(t)
	f.newLine(f.emily, f.giuseppe)
	toLucia := f.newLine(f.emily, f.lucia)
	f.trash(t, f.line(toLucia))
	other := newOtherCaseLine(t, f)

	for name, root := range map[string]string{
		"no line": f.anna, "an applicant": f.emily, "trashed line": f.lucia, "missing": missingID,
		"another case": other, "malformed": "x", "empty": "",
	} {
		t.Run(name, func(t *testing.T) {
			assertFieldError(t, f.c.DoV("PATCH", casePath(f.id), map[string]any{"pursued_root_person_id": root}), "pursued_root_person_id")
		})
	}

	f.restore(f.line(toLucia))
	require.Equal(t, http.StatusOK, f.setParents(f.anna, f.giuseppe, f.lucia).Code)
	f.trash(t, f.person(f.anna)) // hides every line
	assertFieldError(t, f.c.DoV("PATCH", casePath(f.id), map[string]any{"pursued_root_person_id": f.giuseppe}), "pursued_root_person_id")
	assert.Nil(t, f.pursuedRoot())
}

// newOtherCaseLine creates another case with a claim line, and returns its root ancestor.
func newOtherCaseLine(t *testing.T, f *family) string {
	t.Helper()
	c := f.createCase(t)
	root := f.createPerson(t, c, "Paolo")
	f.createLine(t, c, f.createChild(t, c, "Carla", root), root)
	return root
}

// Scenario 12
func TestPursuedRoot_ClearedWithItsLastLine(t *testing.T) {
	for name, hide := range map[string]func(f *family, last string) string{
		"line trashed":            func(f *family, last string) string { return f.line(last) },
		"root ancestor trashed":   func(f *family, _ string) string { return f.person(f.giuseppe) },
		"applicant trashed":       func(f *family, _ string) string { return f.person(f.sofi) },
		"someone between trashed": func(f *family, _ string) string { return f.person(f.anna) },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFamily(t)
			first, last := f.newLine(f.emily, f.giuseppe), f.newLine(f.sofi, f.giuseppe)
			f.newLine(f.emily, f.lucia)
			f.pursue(f.giuseppe)

			f.trash(t, f.line(first))
			assert.Equal(t, f.giuseppe, f.pursuedRoot(), "another line still leads to him")
			before := f.getCase(t, f.id)

			path := hide(f, last)
			f.trash(t, path)
			assert.Nil(t, f.pursuedRoot())
			assert.Greater(t, version(t, f.getCase(t, f.id)), version(t, before))
			entry := f.lastEntry(t, f.id, "case", f.id)
			assert.Equal(t, "updated", entry.Action)
			assert.Equal(t, []testhelpers.Change{{Field: "pursued_root_person_id", From: f.giuseppe, To: nil}}, entry.Changes)

			f.restore(path)
			assert.Nil(t, f.pursuedRoot(), "restoring does not choose again")
		})
	}
}

func TestPursuedRoot_ClearedOnlyIfTheDeleteIsSaved(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	f.pursue(f.giuseppe)
	testhelpers.FailActivityLogWrites(t, f.db)

	assert.Equal(t, http.StatusInternalServerError, f.c.DoV("DELETE", f.line(line), nil).Code)
	assert.Equal(t, http.StatusInternalServerError, f.c.DoV("DELETE", f.person(f.anna), nil).Code)
	assert.Equal(t, f.giuseppe, f.pursuedRoot())
	assert.Equal(t, []string{line}, f.pursuedLines())
}

// ---------------------------------------------------------------------------
// Pursued claim lines
// ---------------------------------------------------------------------------

// Scenarios 13 and 15
func TestPursuedLines_FollowTheRootWhateverTheirStatus(t *testing.T) {
	f := newFamily(t)
	emily := f.newLine(f.emily, f.giuseppe)
	f.pursue(f.giuseppe)

	for _, status := range []string{"eligible", "ineligible", "paused", "researching", "not_yet_researched"} {
		rec := f.c.DoV("PATCH", f.line(emily), map[string]any{"status": status})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, true, decode(t, rec)["pursued"], status)
		assert.Equal(t, f.giuseppe, f.pursuedRoot(), status)
	}

	rec := f.tryLine(f.sofi, f.giuseppe)
	require.Equal(t, http.StatusCreated, rec.Code)
	created := decode(t, rec)
	assert.Equal(t, true, created["pursued"], "a line created later is pursued")
	sofi := created["id"].(string)

	f.trash(t, f.line(sofi)) // Scenario 17
	assert.Equal(t, []string{emily}, f.pursuedLines())
	f.restore(f.line(sofi))
	assert.ElementsMatch(t, []string{emily, sofi}, f.pursuedLines(), "a line restored later is pursued")
}

// ---------------------------------------------------------------------------
// Protecting the path
// ---------------------------------------------------------------------------

// Scenarios 18 and 19
func TestParentLink_UsedByAClaimLine_CannotBeRemoved(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	before := f.contents(t, f.id)
	const name = "Claim line for Emily Rossi through Giuseppe Rossi"

	for what, rec := range map[string]*httptest.ResponseRecorder{
		"from the child":           f.setParents(f.anna, f.lucia),
		"from the parent":          f.c.DoV("PATCH", f.person(f.giuseppe), map[string]any{"child_ids": []string{}}),
		"lower down":               f.setParents(f.emily),
		"lower down, from parent":  f.c.DoV("PATCH", f.person(f.anna), map[string]any{"child_ids": []string{f.sofi}}),
		"replaced by someone else": f.setParents(f.emily, f.sofi),
	} {
		require.Equal(t, http.StatusConflict, rec.Code, "%s: %s", what, rec.Body.String())
		_, message := errorBody(t, rec)
		assert.Contains(t, message, name, what)
	}
	assert.Equal(t, before, f.contents(t, f.id))

	f.trash(t, f.person(f.giuseppe)) // the line is hidden, but still needs the links left
	rec := f.setParents(f.emily)
	require.Equal(t, http.StatusConflict, rec.Code)
	_, message := errorBody(t, rec)
	assert.Contains(t, message, name)
	assert.Contains(t, message, "hidden")
	f.restore(f.person(f.giuseppe))

	assert.Equal(t, http.StatusOK, f.setParents(f.anna, f.giuseppe).Code, "Lucia is on no path")
	assert.Equal(t, http.StatusOK, f.setParents(f.sofi).Code, "Sofia is on no path")

	f.trash(t, f.line(line))
	assert.Equal(t, http.StatusOK, f.setParents(f.emily).Code, "a trashed line protects nothing")
}

// Scenario 20
func TestParentLink_RemovedWhileLineIsCreated_OnlyOneSucceeds(t *testing.T) {
	f := newFamily(t)
	emilyVersion := version(t, f.get(t, f.id, "people", f.emily))
	for range 10 {
		tx := f.begin(t)
		_, err := tx.Exec(`SELECT id FROM cases WHERE id = $1 FOR UPDATE`, f.id)
		require.NoError(t, err)
		create := f.inBackground("POST", casePath(f.id)+"/claim-lines",
			map[string]any{"applicant_person_id": f.emily, "root_person_id": f.giuseppe})
		remove := f.inBackground("PATCH", f.person(f.emily), map[string]any{"parent_ids": []string{}, "version": emilyVersion})
		waitForBlockedQuery(t, f.env)
		require.NoError(t, tx.Commit())

		created, removed := await(t, create), await(t, remove)
		if created.Code == http.StatusCreated {
			assert.Equal(t, http.StatusConflict, removed.Code, removed.Body.String())
			line := decode(t, created)["id"].(string)
			f.trash(t, f.line(line))
			continue
		}
		require.Equal(t, http.StatusConflict, created.Code, created.Body.String())
		require.Equal(t, http.StatusOK, removed.Code, removed.Body.String())
		restored := f.setParents(f.emily, f.anna)
		require.Equal(t, http.StatusOK, restored.Code)
		emilyVersion = version(t, decode(t, restored))
	}
}

// ---------------------------------------------------------------------------
// Trash
// ---------------------------------------------------------------------------

// Scenario 21
func TestClaimLine_HiddenWithAnyoneOnItsPath(t *testing.T) {
	f := newFamily(t)
	line := f.newLine(f.emily, f.giuseppe)
	other := f.newLine(f.sofi, f.anna)

	for name, id := range map[string]string{"root": f.giuseppe, "applicant": f.emily} {
		f.trash(t, f.person(id))
		assert.Equal(t, []string{other}, ids(f.list(t, casePath(f.id)+"/claim-lines")), name)
		assert.Equal(t, http.StatusNotFound, f.c.Do("PATCH", f.line(line), map[string]any{"version": 1, "status": "eligible"}).Code, name)
		assert.Equal(t, 1.0, f.getCase(t, f.id)["claim_line_summary"].(map[string]any)["total"], name)
		f.restore(f.person(id))
		assert.ElementsMatch(t, []string{line, other}, ids(f.list(t, casePath(f.id)+"/claim-lines")), name)
	}
	f.trash(t, f.person(f.anna))
	assert.Empty(t, f.list(t, casePath(f.id)+"/claim-lines"))
	f.restore(f.person(f.anna))
	assert.Len(t, f.list(t, casePath(f.id)+"/claim-lines"), 2)
}

// Scenario 22
func TestClaimLine_RestoreRechecksEverything(t *testing.T) {
	refused := func(t *testing.T, f *family, line, want string) {
		t.Helper()
		rec := f.c.Do("POST", f.line(line)+"/restore", nil)
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		_, message := errorBody(t, rec)
		assert.Contains(t, message, want)
	}
	setup := func(t *testing.T) (*family, string) {
		f := newFamily(t)
		line := f.newLine(f.emily, f.giuseppe)
		f.trash(t, f.line(line))
		return f, line
	}

	t.Run("replaced", func(t *testing.T) {
		f, line := setup(t)
		replacement := f.newLine(f.emily, f.giuseppe)
		refused(t, f, line, "already has a claim line")
		f.trash(t, f.line(replacement))
		f.restore(f.line(line))
	})
	t.Run("someone trashed", func(t *testing.T) {
		f, line := setup(t)
		f.trash(t, f.person(f.anna))
		refused(t, f, line, "Anna Rossi")
		f.restore(f.person(f.anna))
		f.restore(f.line(line))
	})
	t.Run("link removed", func(t *testing.T) {
		f, line := setup(t)
		require.Equal(t, http.StatusOK, f.setParents(f.anna, f.lucia).Code)
		refused(t, f, line, "parent link")
		require.Equal(t, http.StatusOK, f.setParents(f.anna, f.lucia, f.giuseppe).Code)
		f.restore(f.line(line))
	})
	t.Run("case trashed", func(t *testing.T) {
		f, line := setup(t)
		f.trash(t, casePath(f.id))
		refused(t, f, line, "case is in the trash")
	})
}

// Scenarios 23 and 24
func TestPersonDelete_CountsAndDeletesLinesTheyAreOn(t *testing.T) {
	f := newFamily(t)
	toGiuseppe, toLucia := f.newLine(f.emily, f.giuseppe), f.newLine(f.emily, f.lucia)
	fromSofi := f.newLine(f.sofi, f.giuseppe)
	old := f.newLine(f.sofi, f.lucia)
	f.trash(t, f.line(old))
	f.pursue(f.giuseppe)

	for id, want := range map[string][2]float64{ // claim lines, pursued ones
		f.anna: {3, 2}, f.giuseppe: {2, 2}, f.lucia: {1, 0}, f.emily: {2, 1}, f.sofi: {1, 1},
	} {
		got := f.impact(t, f.person(id))
		assert.Equal(t, want, [2]float64{got["claim_lines"].(float64), got["pursued_claim_lines"].(float64)})
	}

	f.trash(t, f.person(f.anna))
	got := f.impact(t, f.person(f.anna))
	assert.Equal(t, 4.0, got["claim_lines"], "the one trashed separately goes too")
	assert.Equal(t, 0.0, got["pursued_claim_lines"])

	f.permanentlyDelete(t, f.person(f.anna))
	assert.ElementsMatch(t, []string{toGiuseppe, toLucia, fromSofi, old}, f.permanentlyDeleted(t, f.id, "claim_line"))
	var left int
	require.NoError(t, f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM claim_lines) + (SELECT COUNT(*) FROM claim_line_members)`).Scan(&left))
	assert.Zero(t, left)
}

func TestPermanentDelete_CaseWithClaimLines(t *testing.T) {
	f := newFamily(t)
	f.newLine(f.emily, f.giuseppe)
	f.pursue(f.giuseppe)
	f.trash(t, casePath(f.id))
	f.permanentlyDelete(t, casePath(f.id))
	assert.Equal(t, http.StatusNotFound, f.c.Do("GET", casePath(f.id), nil).Code)
}
