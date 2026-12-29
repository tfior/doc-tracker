// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.

package comparison

import "context"

// CaseChecker is what this module needs from the cases module.
type CaseChecker interface {
	RequireVisible(ctx context.Context, caseID string) error
}

// Records gives this module a case's visible records, from the modules that
// own them.
type Records interface {
	People(ctx context.Context, caseID string) ([]Person, error)
	LifeEvents(ctx context.Context, caseID string) ([]LifeEvent, error)
	Documents(ctx context.Context, caseID string) ([]Document, error)
	// ClaimLineScope is everyone on a claim line, from the root ancestor down.
	ClaimLineScope(ctx context.Context, caseID, claimLineID string) (Scope, error)
	// ApplicationScope is everyone on its applicants' pursued claim lines, in
	// packet order, and its own documents.
	ApplicationScope(ctx context.Context, caseID, applicationID string) (Scope, error)
}

type Service struct {
	cases   CaseChecker
	records Records
}

func NewService(cases CaseChecker, records Records) *Service {
	return &Service{cases: cases, records: records}
}

// ForClaimLine compares the documents of everyone on a claim line.
func (s *Service) ForClaimLine(ctx context.Context, caseID, claimLineID string) (*Comparison, error) {
	return s.compare(ctx, caseID, claimLineID, s.records.ClaimLineScope)
}

// ForApplication compares an application's documents.
func (s *Service) ForApplication(ctx context.Context, caseID, applicationID string) (*Comparison, error) {
	return s.compare(ctx, caseID, applicationID, s.records.ApplicationScope)
}

func (s *Service) compare(ctx context.Context, caseID, id string,
	scopeOf func(ctx context.Context, caseID, id string) (Scope, error)) (*Comparison, error) {
	if err := s.cases.RequireVisible(ctx, caseID); err != nil {
		return nil, err
	}
	scope, err := scopeOf(ctx, caseID, id)
	if err != nil {
		return nil, err
	}
	people, err := s.records.People(ctx, caseID)
	if err != nil {
		return nil, err
	}
	events, err := s.records.LifeEvents(ctx, caseID)
	if err != nil {
		return nil, err
	}
	docs, err := s.records.Documents(ctx, caseID)
	if err != nil {
		return nil, err
	}
	return build(scope, people, events, docs), nil
}
