// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package applications

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

// CaseChecker is what this module needs from the cases module.
type CaseChecker interface {
	RequireVisible(ctx context.Context, caseID string) error
	LockActive(ctx context.Context, caseID string) error
}

// PersonChecker is what this module needs from the people module.
type PersonChecker interface {
	RequireActive(ctx context.Context, caseID, personID string) error
}

// Documents is what this module needs from the documents module, which owns
// what is in the packet, what is ready, and which applications a document is
// limited to.
type Documents interface {
	PacketDocuments(ctx context.Context, caseID string) ([]PacketDocument, error)
	RemoveApplication(ctx context.Context, caseID, applicationID string) error
}

type Service struct {
	store     Store
	db        *sql.DB
	rec       *activitylog.Recorder
	cases     CaseChecker
	people    PersonChecker
	documents Documents
	userID    func(context.Context) (string, bool)
}

// NewService returns the applications service. userID gives the user making a
// request, who is recorded on sign-offs.
func NewService(store Store, db *sql.DB, log *activitylog.Service, cases CaseChecker, people PersonChecker, documents Documents,
	userID func(context.Context) (string, bool)) *Service {
	return &Service{store: store, db: db, rec: log.For("application", store.LogName),
		cases: cases, people: people, documents: documents, userID: userID}
}

func (s *Service) currentUser(ctx context.Context) (string, error) {
	id, ok := s.userID(ctx)
	if !ok {
		return "", errors.New("no user in the request context")
	}
	return id, nil
}

// ListApplications returns a case's applications, oldest first.
func (s *Service) ListApplications(ctx context.Context, caseID string) ([]Application, error) {
	if err := s.cases.RequireVisible(ctx, caseID); err != nil {
		return nil, platform.MapNotFound(err, ErrNotFound)
	}
	return s.load(ctx, caseID)
}

// load reads every application in a case with everything derived.
func (s *Service) load(ctx context.Context, caseID string) ([]Application, error) {
	apps, err := s.store.List(ctx, caseID)
	if err != nil || len(apps) == 0 {
		return apps, err
	}
	people, err := s.store.People(ctx, caseID)
	if err != nil {
		return nil, err
	}
	applicants, err := s.store.Applicants(ctx, caseID)
	if err != nil {
		return nil, err
	}
	lines, err := s.store.PursuedLines(ctx, caseID)
	if err != nil {
		return nil, err
	}
	signOffs, err := s.store.LatestSignOffs(ctx, caseID)
	if err != nil {
		return nil, err
	}
	docs, err := s.documents.PacketDocuments(ctx, caseID)
	if err != nil {
		return nil, err
	}
	rank := make(map[string]int, len(people))
	for i, p := range people {
		rank[p.id] = i
	}
	for i := range apps {
		a := &apps[i]
		a.Applicants = []Applicant{}
		for _, p := range people {
			if slices.Contains(applicants[a.ID], p.id) {
				a.Applicants = append(a.Applicants, Applicant{PersonID: p.id, Name: p.name, InTrash: !p.visible, ClaimLine: lines[p.id]})
			}
		}
		a.SignOff = signOffs[a.ID]
		a.derive(docs, rank)
	}
	return apps, nil
}

func (s *Service) get(ctx context.Context, caseID, id string) (*Application, error) {
	apps, err := s.load(ctx, caseID)
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if strings.EqualFold(apps[i].ID, id) {
			return &apps[i], nil
		}
	}
	return nil, ErrNotFound
}

// getForChange returns an application about to be changed, after checking the
// version the change is based on.
func (s *Service) getForChange(ctx context.Context, caseID, id string, version int) (*Application, error) {
	a, err := s.get(ctx, caseID, id)
	if err != nil {
		return nil, err
	}
	return a, platform.CheckVersion(a.Version, version)
}

// Packet returns everyone on an application's pursued claim lines, and its
// documents, both in packet order.
func (s *Service) Packet(ctx context.Context, caseID, id string) (personIDs, documentIDs []string, err error) {
	a, err := s.get(ctx, caseID, id)
	if err != nil {
		return nil, nil, err
	}
	return a.peopleOnLines, a.DocumentIDs, nil
}

// UsedBy returns, for each document that any of a case's applications includes,
// the IDs of those applications (domain rule 20). Called by the documents module.
func (s *Service) UsedBy(ctx context.Context, caseID string) (map[string][]string, error) {
	apps, err := s.load(ctx, caseID)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, a := range apps {
		for _, id := range a.DocumentIDs {
			out[id] = append(out[id], a.ID)
		}
	}
	return out, nil
}

// AllInCase reports whether every ID is an application in the case. Called by
// the documents module.
func (s *Service) AllInCase(ctx context.Context, caseID string, ids []string) (bool, error) {
	return s.store.AllInCase(ctx, caseID, ids)
}

// write runs a change to a case's applications. The case is locked exclusively,
// so nothing an application depends on can change at the same time: a sign-off
// never covers something its user did not see.
func (s *Service) write(ctx context.Context, caseID string, fn func(ctx context.Context) error) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.cases.LockActive(ctx, caseID); err != nil {
			return platform.MapNotFound(err, ErrNotFound)
		}
		return fn(ctx)
	})
}

func (s *Service) CreateApplication(ctx context.Context, caseID string, input Input) (*Application, error) {
	var a *Application
	err := s.write(ctx, caseID, func(ctx context.Context) error {
		id, err := s.store.Create(ctx, caseID, input)
		if err != nil {
			return err
		}
		if err := s.setApplicants(ctx, caseID, id, nil, input.ApplicantIDs); err != nil {
			return err
		}
		if a, err = s.get(ctx, caseID, id); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "created", id, nil)
	})
	return a, err
}

func (s *Service) UpdateApplication(ctx context.Context, caseID, id string, input Input) (*Application, error) {
	var a *Application
	err := s.write(ctx, caseID, func(ctx context.Context) error {
		before, err := s.getForChange(ctx, caseID, id, input.Version)
		if err != nil {
			return err
		}
		if err := s.store.Update(ctx, before.ID, input); err != nil {
			return err
		}
		if err := s.setApplicants(ctx, caseID, before.ID, before.Applicants, input.ApplicantIDs); err != nil {
			return err
		}
		after, err := s.get(ctx, caseID, id)
		if err != nil {
			return err
		}
		if err := s.rec.Record(ctx, caseID, "updated", before.ID, activitylog.Diff(before.logFields(), after.logFields())); err != nil {
			return err
		}
		if err := s.RecheckSignOffs(ctx, caseID); err != nil {
			return err
		}
		a, err = s.get(ctx, caseID, id)
		return err
	})
	return a, err
}

// setApplicants makes an application's applicants exactly those listed, or
// leaves them alone when the list is nil. Someone being added must be a visible
// person in the case; someone already an applicant may be in the trash.
func (s *Service) setApplicants(ctx context.Context, caseID, id string, current []Applicant, list *[]string) error {
	if list == nil {
		return nil
	}
	for _, personID := range *list {
		if slices.ContainsFunc(current, func(p Applicant) bool { return strings.EqualFold(p.PersonID, personID) }) {
			continue
		}
		if err := s.people.RequireActive(ctx, caseID, personID); errors.Is(err, platform.ErrNotFound) {
			return platform.InvalidField("applicant_person_ids", "invalid_value", "Choose people in this case who are not in the trash.")
		} else if err != nil {
			return err
		}
	}
	return s.store.SetApplicants(ctx, caseID, id, *list)
}

// DeleteApplication permanently deletes an application and its sign-offs. A
// document limited only to it is no longer limited, which may add the document
// to another application.
func (s *Service) DeleteApplication(ctx context.Context, caseID, id string, version int) error {
	return s.write(ctx, caseID, func(ctx context.Context) error {
		a, err := s.getForChange(ctx, caseID, id, version)
		if err != nil {
			return err
		}
		if err := s.documents.RemoveApplication(ctx, caseID, a.ID); err != nil {
			return err
		}
		if err := s.store.Delete(ctx, a.ID); err != nil {
			return err
		}
		if err := s.rec.Named(ctx, caseID, "permanently_deleted", a.ID, a.Name, nil); err != nil {
			return err
		}
		return s.RecheckSignOffs(ctx, caseID)
	})
}

// SignOff records that the current user reviewed an application and it is ready
// to submit. A note is required when a claim line is not eligible.
func (s *Service) SignOff(ctx context.Context, caseID, id string, version int, note string) (*Application, error) {
	var a *Application
	err := s.write(ctx, caseID, func(ctx context.Context) error {
		before, err := s.getForChange(ctx, caseID, id, version)
		if err != nil {
			return err
		}
		switch before.Status {
		case StatusReadyForSubmission:
			return platform.Conflict("This application is already signed off.")
		case StatusPreparing:
			return platform.Conflict("This application is not ready for review yet. Every applicant needs a pursued claim line, and every document must be ready.")
		}
		notEligible := []string{}
		for _, p := range before.Applicants {
			if p.ClaimLine.Status != "eligible" {
				notEligible = append(notEligible, p.Name)
			}
		}
		if note == "" && len(notEligible) > 0 {
			return platform.InvalidField("note", "required",
				"These applicants' claim lines are not eligible: "+strings.Join(notEligible, ", ")+". Say why the application is ready anyway.")
		}
		userID, err := s.currentUser(ctx)
		if err != nil {
			return err
		}
		if err := s.store.CreateSignOff(ctx, before.ID, userID, note, before.basisNow()); err != nil {
			return err
		}
		if err := s.rec.Record(ctx, caseID, "signed_off", before.ID, nil); err != nil {
			return err
		}
		a, err = s.get(ctx, caseID, id)
		return err
	})
	return a, err
}

// WithdrawSignOff ends an application's current sign-off.
func (s *Service) WithdrawSignOff(ctx context.Context, caseID, id string, version int) (*Application, error) {
	var a *Application
	err := s.write(ctx, caseID, func(ctx context.Context) error {
		before, err := s.getForChange(ctx, caseID, id, version)
		if err != nil {
			return err
		}
		if !before.SignOff.current() {
			return platform.Conflict("This application is not signed off.")
		}
		if err := s.endSignOff(ctx, caseID, before, "sign_off_withdrawn", []EndReason{{Code: reasonWithdrawn}}); err != nil {
			return err
		}
		a, err = s.get(ctx, caseID, id)
		return err
	})
	return a, err
}

func (s *Service) endSignOff(ctx context.Context, caseID string, a *Application, action string, reasons []EndReason) error {
	userID, err := s.currentUser(ctx)
	if err != nil {
		return err
	}
	ended, err := s.store.EndSignOff(ctx, a.ID, a.SignOff.ID, userID, reasons)
	if err != nil || !ended {
		return err
	}
	return s.rec.Record(ctx, caseID, action, a.ID, nil)
}

// RecheckSignOffs ends every sign-off in a case that no longer covers its
// application as it is (domain rule 19). Whatever changes a document, claim
// line, life event, applicant or root ancestor calls it last, in the same
// transaction, so the lapse is recorded against the change that caused it.
func (s *Service) RecheckSignOffs(ctx context.Context, caseID string) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if any, err := s.store.HasCurrentSignOff(ctx, caseID); err != nil || !any {
			return err
		}
		apps, err := s.load(ctx, caseID)
		if err != nil {
			return err
		}
		for i := range apps {
			a := &apps[i]
			if !a.SignOff.current() {
				continue
			}
			if reasons := a.reasonsToEnd(a.SignOff.basis); len(reasons) > 0 {
				if err := s.endSignOff(ctx, caseID, a, "sign_off_lapsed", reasons); err != nil {
					return err
				}
				continue
			}
			// What is left to differ is a claim line that became eligible.
			if now := a.basisNow(); !reflect.DeepEqual(now.Applicants, a.SignOff.basis.Applicants) {
				if err := s.store.SetBasis(ctx, a.SignOff.ID, now); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// LogDeletedWithPerson removes a person from their applications, logging the
// change to each. The trash module calls it inside the permanent delete,
// before the person is removed.
func (s *Service) LogDeletedWithPerson(ctx context.Context, caseID, personID string) error {
	apps, err := s.load(ctx, caseID)
	if err != nil {
		return err
	}
	for i := range apps {
		before := apps[i]
		after := before
		after.Applicants = slices.DeleteFunc(slices.Clone(before.Applicants),
			func(p Applicant) bool { return strings.EqualFold(p.PersonID, personID) })
		if len(after.Applicants) == len(before.Applicants) {
			continue
		}
		if err := s.store.RemoveApplicant(ctx, before.ID, personID); err != nil {
			return err
		}
		if err := s.rec.Record(ctx, caseID, "updated", before.ID, activitylog.Diff(before.logFields(), after.logFields())); err != nil {
			return err
		}
	}
	return nil
}
