/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { get, post, patch, del, type Items } from './client';

export interface Case {
  id: string;
  title: string;
  status: string;
  notes: string | null;
  /** The root ancestor the case pursues; null until one is chosen. */
  pursued_root_person_id: string | null;
  /** When the case was archived; null for a case that is not. */
  archived_at: string | null;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface ClaimLineSummary {
  total: number;
  not_yet_researched: number;
  researching: number;
  paused: number;
  ineligible: number;
  eligible: number;
}

/** The count of a case's Documents in the packet in each readiness status. */
export interface Progress {
  ready: number;
  in_progress: number;
  not_started: number;
}

/** A case as the case list shows it. */
export interface CaseSummary extends Case {
  progress: Progress;
}

export interface CaseDetail extends Case {
  claim_line_summary: ClaimLineSummary;
  progress: Progress;
}

interface CasePage extends Items<CaseSummary> {
  page: number;
  per_page: number;
}

/** What the case list shows. An empty q or status matches every case. */
export interface CaseFilter {
  /** Archived cases instead of current ones. */
  archived: boolean;
  status: string;
  q: string;
}

export interface CaseInput {
  title: string;
  status: string;
  notes: string | null;
}

// The largest page the server allows.
const PER_PAGE = 200;

/** Fetches every case that matches, one page after another. */
export async function listCases({ archived, status, q }: CaseFilter): Promise<Items<CaseSummary>> {
  const filter = { ...(archived && { archived: 'true' }), ...(status && { status }), ...(q && { q }) };
  const items: CaseSummary[] = [];
  for (let page = 1; ; page++) {
    const res = await get<CasePage>('/cases', { ...filter, page, per_page: PER_PAGE });
    items.push(...res.items);
    if (res.items.length === 0 || items.length >= res.total) {
      return { items, total: res.total };
    }
  }
}

export function getCase(caseId: string): Promise<CaseDetail> {
  return get<CaseDetail>(`/cases/${caseId}`);
}

export function createCase(input: Pick<CaseInput, 'title' | 'notes'>): Promise<Case> {
  return post<Case>('/cases', input);
}

export function updateCase(
  caseId: string,
  version: number,
  input: Partial<CaseInput & Pick<Case, 'pursued_root_person_id'>>,
): Promise<Case> {
  return patch<Case>(`/cases/${caseId}`, { version, ...input });
}

export function archiveCase(caseId: string): Promise<Case> {
  return post<Case>(`/cases/${caseId}/archive`);
}

export function unarchiveCase(caseId: string): Promise<Case> {
  return post<Case>(`/cases/${caseId}/unarchive`);
}

export function deleteCase(caseId: string, version: number): Promise<void> {
  return del(`/cases/${caseId}`, { version });
}
