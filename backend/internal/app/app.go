// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

// Package app assembles the HTTP application from its modules. It is the only
// place where modules are wired together, and it is used both by the server
// and by tests, so tests exercise exactly what runs in production.
package app

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/internal/auth"
	"github.com/tfior/doc-tracker/internal/cases"
	"github.com/tfior/doc-tracker/internal/claimlines"
	"github.com/tfior/doc-tracker/internal/documents"
	"github.com/tfior/doc-tracker/internal/lifeevents"
	"github.com/tfior/doc-tracker/internal/people"
	"github.com/tfior/doc-tracker/internal/trash"
	"github.com/tfior/doc-tracker/internal/users"
	"github.com/tfior/doc-tracker/platform"
)

// NewHandler returns the complete HTTP handler: every module's routes behind
// the authentication middleware.
func NewHandler(db *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	authSvc := auth.NewService(auth.NewSessionStore(), users.NewService(users.NewStore(db)))
	actlogSvc := activitylog.NewService(activitylog.NewStore(db), auth.UserIDFromContext)

	casesSvc := cases.NewService(cases.NewStore(db), db, actlogSvc)
	peopleSvc := people.NewService(people.NewStore(db), db, actlogSvc, casesSvc)
	lifeEventsSvc := lifeevents.NewService(lifeevents.NewStore(db), db, actlogSvc, casesSvc, peopleSvc)
	documentsSvc := documents.NewService(documents.NewStore(db), db, actlogSvc, casesSvc, peopleSvc, lifeEventsSvc,
		auth.UserIDFromContext)
	lifeEventsSvc.SetDocumentMover(documentsSvc)
	casesSvc.SetProgressCounter(progressCounter{documentsSvc})
	peopleSvc.SetVitalEvents(lifeEventsSvc)
	claimLinesSvc := claimlines.NewService(claimlines.NewStore(db), db, actlogSvc, casesSvc, peopleSvc)
	peopleSvc.SetClaimLines(claimLinesSvc)
	trashSvc := trash.NewService(trash.NewStore(db), db, trash.Owners{
		Cases:      casesSvc,
		People:     peopleSvc,
		LifeEvents: lifeEventsSvc,
		Marriages:  lifeEventsSvc,
		Documents:  documentsSvc,
		ClaimLines: claimLinesSvc,

		WithPerson:    []trash.PersonDependent{peopleSvc, lifeEventsSvc, documentsSvc, claimLinesSvc},
		WithLifeEvent: []trash.LifeEventDependent{documentsSvc},
	}, auth.UserIDFromContext)

	for _, r := range []platform.RouteRegistrar{
		auth.NewHandler(authSvc),
		cases.NewHandler(casesSvc),
		people.NewHandler(peopleSvc),
		claimlines.NewHandler(claimLinesSvc),
		lifeevents.NewHandler(lifeEventsSvc),
		documents.NewHandler(documentsSvc),
		trash.NewHandler(trashSvc),
	} {
		r.RegisterRoutes(mux)
	}

	return auth.Middleware(authSvc)(platform.ValidIDs(mux))
}

// progressCounter gives the cases service the documents service's progress
// counts in the cases module's own type.
type progressCounter struct{ docs *documents.Service }

func (p progressCounter) Progress(ctx context.Context, caseIDs []string) (map[string]cases.Progress, error) {
	counts, err := p.docs.Progress(ctx, caseIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]cases.Progress, len(counts))
	for id, c := range counts {
		out[id] = cases.Progress{Ready: c.Ready, InProgress: c.InProgress, NotStarted: c.NotStarted}
	}
	return out, nil
}
