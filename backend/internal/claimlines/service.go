// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package claimlines

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

// PersonChecker is what this module needs from the people module.
type PersonChecker interface {
	RequireActive(ctx context.Context, caseID, personID string) error
}

// CaseChecker is what this module needs from the cases module.
type CaseChecker interface {
	RequireVisible(ctx context.Context, caseID string) error
	RequireActive(ctx context.Context, caseID string) error
	LockActive(ctx context.Context, caseID string) error
	ClearUnusedRoot(ctx context.Context, caseID string) error
}

// SignOffs is what this module needs from the applications module: ending the
// sign-offs that a change here means no longer apply.
type SignOffs interface {
	RecheckSignOffs(ctx context.Context, caseID string) error
}

type Service struct {
	store    Store
	db       *sql.DB
	log      *activitylog.Service
	rec      *activitylog.Recorder
	cases    CaseChecker
	people   PersonChecker
	signOffs SignOffs
}

func NewService(store Store, db *sql.DB, log *activitylog.Service, cases CaseChecker, people PersonChecker) *Service {
	return &Service{store: store, db: db, log: log, rec: log.For("claim_line", store.LogName), cases: cases, people: people}
}

// SetSignOffs supplies the applications module. It is set after construction
// because the applications module also depends on this one.
func (s *Service) SetSignOffs(signOffs SignOffs) {
	s.signOffs = signOffs
}

func (s *Service) ListClaimLines(ctx context.Context, caseID string) ([]ClaimLine, error) {
	if err := s.cases.RequireVisible(ctx, caseID); err != nil {
		return nil, platform.MapNotFound(err, ErrNotFound)
	}
	return s.store.ListClaimLines(ctx, caseID)
}

// requireCase checks that the case can be changed. Every write starts with it,
// before locking anything else (see cases.Service.RequireActive).
func (s *Service) requireCase(ctx context.Context, caseID string) error {
	return platform.MapNotFound(s.cases.RequireActive(ctx, caseID), ErrNotFound)
}

// CreateClaimLine adds a claim line for an applicant and a root ancestor. Its
// path comes from the family links, and is chosen by the request when there is
// more than one. The case is locked exclusively, so no link can change until
// the line that depends on it is saved.
func (s *Service) CreateClaimLine(ctx context.Context, caseID string, input CreateClaimLineInput) (*ClaimLine, error) {
	var cl *ClaimLine
	err := platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.cases.LockActive(ctx, caseID); err != nil {
			return platform.MapNotFound(err, ErrNotFound)
		}
		for _, id := range []string{input.ApplicantPersonID, input.RootPersonID} {
			if err := s.people.RequireActive(ctx, caseID, id); err != nil {
				return platform.MapNotFound(err, ErrNotFound)
			}
		}
		if err := s.requireNoOther(ctx, input.ApplicantPersonID, input.RootPersonID); err != nil {
			return err
		}
		paths, err := s.store.Paths(ctx, input.ApplicantPersonID, input.RootPersonID)
		if err != nil {
			return err
		}
		if input.Path, err = choosePath(paths, input.Path); err != nil {
			return err
		}
		if cl, err = s.store.CreateClaimLine(ctx, caseID, input); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "created", cl.ID, nil)
	})
	return cl, err
}

// choosePath returns the path a new claim line follows: the one asked for if it
// is available, or the only one there is.
func choosePath(available [][]string, asked []string) ([]string, error) {
	if len(available) == 0 {
		return nil, platform.Conflict("The applicant does not descend from this root ancestor through the parents recorded in this case.")
	}
	if asked == nil {
		if len(available) > 1 {
			return nil, &PathRequiredError{Paths: available}
		}
		return available[0], nil
	}
	for _, path := range available {
		if slices.EqualFunc(path, asked, strings.EqualFold) {
			return path, nil
		}
	}
	return nil, platform.InvalidField("path", "invalid_value", "This is not a path from the root ancestor to the applicant.")
}

// requireNoOther refuses a second claim line for an applicant and root ancestor
// (domain model, rule 12). A trashed line does not count, but a hidden one does.
func (s *Service) requireNoOther(ctx context.Context, applicantID, rootID string) error {
	id, visible, err := s.store.FindPair(ctx, applicantID, rootID)
	switch {
	case err != nil:
		return err
	case id == "":
		return nil
	case visible:
		return platform.Conflict("This applicant already has a claim line through this root ancestor.")
	}
	return platform.Conflict("This applicant already has a claim line through this root ancestor. " +
		"It is hidden because someone on its path is in the trash. Restore them to see it.")
}

// LinesUsingLink returns the names of the claim lines, other than trashed ones,
// whose path uses a parent link. Called by the people module.
func (s *Service) LinesUsingLink(ctx context.Context, caseID, childID, parentID string) ([]string, error) {
	return s.store.LinesUsingLink(ctx, caseID, childID, parentID)
}

func (s *Service) UpdateClaimLine(ctx context.Context, caseID, lineID string, version int, status *string, notes platform.NullString) (*ClaimLine, error) {
	var cl *ClaimLine
	err := platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.requireCase(ctx, caseID); err != nil {
			return err
		}
		if err := s.store.LockVisible(ctx, caseID, lineID); err != nil {
			return err
		}
		before, err := s.store.Get(ctx, caseID, lineID)
		if err != nil {
			return err
		}
		if err := platform.CheckVersion(before.Version, version); err != nil {
			return err
		}
		if cl, err = s.store.UpdateClaimLine(ctx, caseID, lineID, status, notes); err != nil {
			return err
		}
		if err := s.rec.Record(ctx, caseID, "updated", lineID, activitylog.Diff(before.logFields(), cl.logFields())); err != nil {
			return err
		}
		return s.signOffs.RecheckSignOffs(ctx, caseID)
	})
	return cl, err
}

// DeleteClaimLine moves a claim line to the trash. The case may then have no
// line left to the root ancestor it pursues.
func (s *Service) DeleteClaimLine(ctx context.Context, caseID, lineID string, version int) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.cases.LockActive(ctx, caseID); err != nil {
			return platform.MapNotFound(err, ErrNotFound)
		}
		if err := s.store.LockVisible(ctx, caseID, lineID); err != nil {
			return err
		}
		before, err := s.store.Get(ctx, caseID, lineID)
		if err != nil {
			return err
		}
		if err := platform.CheckVersion(before.Version, version); err != nil {
			return err
		}
		if err := s.store.DeleteClaimLine(ctx, caseID, lineID); err != nil {
			return err
		}
		if err := s.rec.Record(ctx, caseID, "deleted", lineID, nil); err != nil {
			return err
		}
		if err := s.cases.ClearUnusedRoot(ctx, caseID); err != nil {
			return err
		}
		return s.signOffs.RecheckSignOffs(ctx, caseID)
	})
}

// Restore takes a claim line out of the trash, checking everything that may have
// changed while it was there. Called by the trash module, which has locked the
// case exclusively.
func (s *Service) Restore(ctx context.Context, caseID, lineID string) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		applicantID, rootID, err := s.store.TrashedPair(ctx, caseID, lineID)
		if err != nil {
			return err
		}
		if err := s.cases.RequireActive(ctx, caseID); errors.Is(err, platform.ErrNotFound) {
			return platform.Conflict("This claim line's case is in the trash. Restore the case first.")
		} else if err != nil {
			return err
		}
		hidden, err := s.store.HiddenOnPath(ctx, lineID)
		if err != nil {
			return err
		}
		if len(hidden) > 0 {
			return platform.Conflict("This claim line's path includes people who are in the trash. Restore them first: %s.",
				strings.Join(hidden, ", "))
		}
		if err := s.requireNoOther(ctx, applicantID, rootID); err != nil {
			return err
		}
		intact, err := s.store.PathIntact(ctx, lineID)
		if err != nil {
			return err
		}
		if !intact {
			return platform.Conflict("A parent link on this claim line's path has been removed. Add it back, or create a new claim line.")
		}
		if err := s.store.Restore(ctx, caseID, lineID); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "restored", lineID, nil)
	})
}

// PermanentDelete deletes a trashed claim line. Called by the trash module.
func (s *Service) PermanentDelete(ctx context.Context, caseID, lineID string) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		name, err := s.store.LogName(ctx, caseID, lineID)
		if err != nil {
			return err
		}
		if err := s.store.PermanentDelete(ctx, caseID, lineID); err != nil {
			return err
		}
		return s.rec.Named(ctx, caseID, "permanently_deleted", lineID, name, nil)
	})
}

// LogDeletedWithPerson permanently deletes the claim lines whose path includes a
// person, and writes a "permanently_deleted" entry for each. The trash module
// calls it inside the permanent delete, before the person is removed.
func (s *Service) LogDeletedWithPerson(ctx context.Context, caseID, personID string) error {
	ids, err := s.store.IDsWithPerson(ctx, caseID, personID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.rec.Record(ctx, caseID, "permanently_deleted", id, nil); err != nil {
			return err
		}
	}
	return s.store.DeleteWithPerson(ctx, caseID, personID)
}
