// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package cases

import (
	"context"
	"database/sql"

	"github.com/tfior/doc-tracker/internal/activitylog"
	"github.com/tfior/doc-tracker/platform"
)

type Service struct {
	store    Store
	progress ProgressCounter
	db       *sql.DB
	log      *activitylog.Service
	rec      *activitylog.Recorder
}

func NewService(store Store, db *sql.DB, log *activitylog.Service) *Service {
	return &Service{store: store, db: db, log: log, rec: log.For("case",
		func(ctx context.Context, _, caseID string) (string, error) { return store.LogName(ctx, caseID) })}
}

// SetProgressCounter supplies the documents module's progress counts. It is
// set after construction because the documents service depends on this one.
func (s *Service) SetProgressCounter(p ProgressCounter) {
	s.progress = p
}

func (s *Service) ListCases(ctx context.Context, f ListFilter, page, perPage int) ([]CaseSummary, int, error) {
	list, total, err := s.store.ListCases(ctx, f, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	progress, err := s.progress.Progress(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	items := make([]CaseSummary, len(list))
	for i, c := range list {
		items[i] = CaseSummary{Case: c, Progress: progress[c.ID]}
	}
	return items, total, nil
}

func (s *Service) GetCase(ctx context.Context, caseID string) (*CaseDetail, error) {
	d, err := s.store.GetCase(ctx, caseID)
	if err != nil {
		return nil, err
	}
	progress, err := s.progress.Progress(ctx, []string{caseID})
	if err != nil {
		return nil, err
	}
	d.Progress = progress[caseID]
	return d, nil
}

// RequireVisible returns an error wrapping platform.ErrNotFound unless the case
// exists and is not in the trash. Other modules call it, through an interface,
// before reading what is in a case.
func (s *Service) RequireVisible(ctx context.Context, caseID string) error {
	return s.store.RequireVisible(ctx, caseID)
}

// RequireActive returns an error unless the case is visible and not archived,
// and locks it for the rest of the transaction. Every write to anything in a
// case calls it before locking anything else, so that writes, archiving and
// deleting the case always take their locks in the same order.
func (s *Service) RequireActive(ctx context.Context, caseID string) error {
	return s.store.RequireActive(ctx, caseID)
}

// RequireNotArchived is RequireActive for changes to records in the trash,
// whose case may itself be in the trash. Called by the trash module.
func (s *Service) RequireNotArchived(ctx context.Context, caseID string) error {
	return s.store.RequireNotArchived(ctx, caseID)
}

func (s *Service) CreateCase(ctx context.Context, title string, notes platform.NullString) (*Case, error) {
	var c *Case
	err := platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		var err error
		if c, err = s.store.CreateCase(ctx, title, notes); err != nil {
			return err
		}
		return s.rec.Record(ctx, c.ID, "created", c.ID, nil)
	})
	return c, err
}

// lockForChange locks an active case about to be changed, checks the version
// the change is based on, and returns the case as it is.
func (s *Service) lockForChange(ctx context.Context, caseID string, version int) (*Case, error) {
	if err := s.store.Lock(ctx, caseID); err != nil {
		return nil, err
	}
	if err := s.store.RequireActive(ctx, caseID); err != nil {
		return nil, err
	}
	c, err := s.store.Get(ctx, caseID)
	if err != nil {
		return nil, err
	}
	return c, platform.CheckVersion(c.Version, version)
}

func (s *Service) UpdateCase(ctx context.Context, caseID string, input UpdateCaseInput) (*Case, error) {
	var c *Case
	err := platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		before, err := s.lockForChange(ctx, caseID, input.Version)
		if err != nil {
			return err
		}
		if c, err = s.store.UpdateCase(ctx, caseID, input); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "updated", caseID, activitylog.Diff(before.logFields(), c.logFields()))
	})
	return c, err
}

// ArchiveCase makes a case read-only and hides it from the default case list.
// Its status stays as it is.
func (s *Service) ArchiveCase(ctx context.Context, caseID string) (*Case, error) {
	return s.setArchived(ctx, caseID, true)
}

// UnarchiveCase makes an archived case active again.
func (s *Service) UnarchiveCase(ctx context.Context, caseID string) (*Case, error) {
	return s.setArchived(ctx, caseID, false)
}

func (s *Service) setArchived(ctx context.Context, caseID string, archived bool) (*Case, error) {
	var c *Case
	err := platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.store.Lock(ctx, caseID); err != nil {
			return err
		}
		before, err := s.store.Get(ctx, caseID)
		if err != nil {
			return err
		}
		action := "archived"
		if !archived {
			action = "unarchived"
		}
		if (before.ArchivedAt != nil) == archived {
			if archived {
				return platform.Conflict("This case is already archived.")
			}
			return platform.Conflict("This case is not archived.")
		}
		if c, err = s.store.SetArchived(ctx, caseID, archived); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, action, caseID, nil)
	})
	return c, err
}

func (s *Service) DeleteCase(ctx context.Context, caseID string, version int) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if _, err := s.lockForChange(ctx, caseID, version); err != nil {
			return err
		}
		if err := s.store.DeleteCase(ctx, caseID); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "deleted", caseID, nil)
	})
}

// Restore takes a case out of the trash. Called by the trash module.
func (s *Service) Restore(ctx context.Context, caseID string) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		if err := s.store.RestoreCase(ctx, caseID); err != nil {
			return err
		}
		return s.rec.Record(ctx, caseID, "restored", caseID, nil)
	})
}

// PermanentDelete deletes a trashed case and everything in it. Called by the trash module.
func (s *Service) PermanentDelete(ctx context.Context, caseID string) error {
	return platform.WithTx(ctx, s.db, func(ctx context.Context) error {
		return s.store.PermanentDeleteCase(ctx, caseID)
	})
}
