// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package applications

import (
	"cmp"
	"maps"
	"slices"
)

// derive works out an application's documents and status (domain rules 17 to
// 19) from its applicants' pursued claim lines and the case's packet
// documents. rank orders the case's people, oldest first.
func (a *Application) derive(docs []PacketDocument, rank map[string]int) {
	// A person on several paths takes their earliest generation.
	generation := map[string]int{}
	allHaveLines := true
	for _, p := range a.Applicants {
		if p.ClaimLine == nil {
			allHaveLines = false
			continue
		}
		for g, id := range p.ClaimLine.Path {
			if was, ok := generation[id]; !ok || g < was {
				generation[id] = g
			}
		}
	}

	comparePeople := func(x, y string) int {
		return cmp.Or(cmp.Compare(generation[x], generation[y]), cmp.Compare(rank[x], rank[y]))
	}
	a.peopleOnLines = slices.SortedFunc(maps.Keys(generation), comparePeople)

	// owner is the person a document is listed under: its own, or for a shared
	// marriage the first spouse who is on a path.
	owner := map[string]string{}
	a.documents = nil
	for _, d := range docs {
		if len(d.LimitedTo) > 0 && !slices.Contains(d.LimitedTo, a.ID) {
			continue
		}
		g, onPath := generation[d.PersonID]
		listed := d.PersonID
		if sg, ok := generation[d.SpouseID]; ok && (!onPath || sg < g) {
			listed, onPath = d.SpouseID, true
		}
		if onPath {
			owner[d.ID] = listed
			a.documents = append(a.documents, d)
		}
	}
	slices.SortStableFunc(a.documents, func(x, y PacketDocument) int {
		return cmp.Or(
			comparePeople(owner[x.ID], owner[y.ID]),
			compareDates(x.EventDate, y.EventDate),
		)
	})

	a.DocumentIDs = []string{}
	a.DocumentsReady = 0
	for _, d := range a.documents {
		a.DocumentIDs = append(a.DocumentIDs, d.ID)
		if d.Ready {
			a.DocumentsReady++
		}
	}
	a.DocumentsTotal = len(a.documents)

	switch {
	case a.SignOff.current():
		// A sign-off that no longer applies has already been ended, by the
		// change that ended it (see Service.RecheckSignOffs).
		a.Status = StatusReadyForSubmission
	case len(a.Applicants) > 0 && allHaveLines && a.DocumentsTotal > 0 && a.DocumentsReady == a.DocumentsTotal:
		a.Status = StatusReadyForReview
	default:
		a.Status = StatusPreparing
	}
}

// compareDates orders partial dates, with a missing one last.
func compareDates(x, y string) int {
	if (x == "") != (y == "") {
		if x == "" {
			return 1
		}
		return -1
	}
	return cmp.Compare(x, y)
}

// basisNow is what a sign-off made now would cover.
func (a *Application) basisNow() basis {
	b := basis{Applicants: []basisApplicant{}, Documents: []basisDocument{}}
	for _, p := range a.Applicants {
		ba := basisApplicant{PersonID: p.PersonID, Name: p.Name}
		if p.ClaimLine != nil {
			ba.ClaimLineID, ba.ClaimLineStatus = p.ClaimLine.ID, p.ClaimLine.Status
		}
		b.Applicants = append(b.Applicants, ba)
	}
	for _, d := range a.documents {
		b.Documents = append(b.Documents, basisDocument{ID: d.ID, Title: d.Title})
	}
	return b
}

// reasonsToEnd compares what a sign-off covers with the application as it is
// now, and returns why the sign-off no longer applies, or nothing if it does.
func (a *Application) reasonsToEnd(was basis) []EndReason {
	now := a.basisNow()
	reasons := []EndReason{}
	add := func(code, name, status string) { reasons = append(reasons, EndReason{code, name, status}) }

	for _, p := range now.Applicants {
		i := slices.IndexFunc(was.Applicants, func(w basisApplicant) bool { return w.PersonID == p.PersonID })
		switch {
		case i < 0:
			add(reasonApplicantAdded, p.Name, "")
		case p.ClaimLineID != was.Applicants[i].ClaimLineID:
			add(reasonClaimLineChanged, p.Name, "")
		case p.ClaimLineStatus != was.Applicants[i].ClaimLineStatus && p.ClaimLineStatus != "eligible":
			add(reasonClaimLineStatus, p.Name, p.ClaimLineStatus)
		}
	}
	for _, w := range was.Applicants {
		if !slices.ContainsFunc(now.Applicants, func(p basisApplicant) bool { return p.PersonID == w.PersonID }) {
			add(reasonApplicantRemoved, w.Name, "")
		}
	}

	// Different applicants or lines bring different documents, which would
	// only repeat the reason.
	if len(reasons) == 0 {
		for _, d := range now.Documents {
			if !slices.ContainsFunc(was.Documents, func(w basisDocument) bool { return w.ID == d.ID }) {
				add(reasonDocumentAdded, d.Title, "")
			}
		}
		for _, w := range was.Documents {
			if !slices.ContainsFunc(now.Documents, func(d basisDocument) bool { return d.ID == w.ID }) {
				add(reasonDocumentRemoved, w.Title, "")
			}
		}
	}
	for _, d := range a.documents {
		if !d.Ready && slices.ContainsFunc(was.Documents, func(w basisDocument) bool { return w.ID == d.ID }) {
			add(reasonDocumentNotReady, d.Title, "")
		}
	}
	return reasons
}
