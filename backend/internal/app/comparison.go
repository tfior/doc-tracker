// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package app

import (
	"context"
	"strings"

	"github.com/tfior/doc-tracker/internal/applications"
	"github.com/tfior/doc-tracker/internal/claimlines"
	"github.com/tfior/doc-tracker/internal/comparison"
	"github.com/tfior/doc-tracker/internal/documents"
	"github.com/tfior/doc-tracker/internal/lifeevents"
	"github.com/tfior/doc-tracker/internal/people"
)

// comparisonRecords gives the comparison service the other modules' records in
// the comparison module's own types.
type comparisonRecords struct {
	people       *people.Service
	lifeEvents   *lifeevents.Service
	documents    *documents.Service
	claimLines   *claimlines.Service
	applications *applications.Service
}

func (r comparisonRecords) People(ctx context.Context, caseID string) ([]comparison.Person, error) {
	list, err := r.people.ListPeople(ctx, caseID)
	out := make([]comparison.Person, len(list))
	for i, p := range list {
		out[i] = comparison.Person{ID: p.ID, Name: p.FirstName + " " + p.LastName, ParentIDs: p.ParentIDs}
	}
	return out, err
}

func (r comparisonRecords) LifeEvents(ctx context.Context, caseID string) ([]comparison.LifeEvent, error) {
	list, err := r.lifeEvents.ListLifeEvents(ctx, caseID)
	out := make([]comparison.LifeEvent, len(list))
	for i, e := range list {
		out[i] = comparison.LifeEvent{ID: e.ID, EventType: e.EventType, PersonID: e.PersonID,
			SpouseID: textOrEmpty(e.SpousePersonID), Date: e.EventDate, Version: e.Version}
	}
	return out, err
}

func (r comparisonRecords) Documents(ctx context.Context, caseID string) ([]comparison.Document, error) {
	list, err := r.documents.ListDocuments(ctx, caseID)
	out := make([]comparison.Document, len(list))
	for i, d := range list {
		out[i] = comparison.Document{
			ID: d.ID, Title: d.Title, DocumentType: d.DocumentType,
			PersonID: d.PersonID, LifeEventID: textOrEmpty(d.LifeEventID),
			Version: d.Version, Needed: d.Needed, DetailsChecked: d.DetailsChecked,
			EventDate: d.RecordedEventDate, MarriageDate: d.RecordedMarriageDate,
			Recorded: map[string]*comparison.Individual{},
		}
		for role, individual := range d.Recorded {
			if individual == nil {
				continue
			}
			out[i].Recorded[role] = &comparison.Individual{
				Name: individual.Name, BirthDate: individual.BirthDate, Age: individual.Age, BirthPlace: individual.BirthPlace,
				BirthWindow: (*comparison.BirthWindow)(individual.BirthWindow),
			}
		}
	}
	return out, err
}

func (r comparisonRecords) ClaimLineScope(ctx context.Context, caseID, claimLineID string) (comparison.Scope, error) {
	lines, err := r.claimLines.ListClaimLines(ctx, caseID)
	if err != nil {
		return comparison.Scope{}, err
	}
	for _, l := range lines {
		if strings.EqualFold(l.ID, claimLineID) {
			return comparison.Scope{PersonIDs: l.Path}, nil
		}
	}
	return comparison.Scope{}, claimlines.ErrNotFound
}

func (r comparisonRecords) ApplicationScope(ctx context.Context, caseID, applicationID string) (comparison.Scope, error) {
	personIDs, documentIDs, err := r.applications.Packet(ctx, caseID, applicationID)
	return comparison.Scope{PersonIDs: personIDs, DocumentIDs: documentIDs}, err
}

func textOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
