/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { get, post, patch, del, type Items } from './client';

export interface ClaimLine {
  id: string;
  case_id: string;
  applicant_person_id: string;
  root_person_id: string;
  /** Everyone on the line, from the root ancestor to the applicant. */
  path: string[];
  /** Whether the root ancestor is the one the case pursues. */
  pursued: boolean;
  status: string;
  notes: string | null;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface NewClaimLine {
  applicant_person_id: string;
  root_person_id: string;
  /** Needed only when more than one path leads to the applicant. */
  path?: string[];
  status: string;
  notes: string | null;
}

export function listClaimLines(caseId: string): Promise<Items<ClaimLine>> {
  return get<Items<ClaimLine>>(`/cases/${caseId}/claim-lines`);
}

export function createClaimLine(caseId: string, input: NewClaimLine): Promise<ClaimLine> {
  return post<ClaimLine>(`/cases/${caseId}/claim-lines`, input);
}

export function updateClaimLine(
  caseId: string,
  lineId: string,
  version: number,
  input: { status?: string; notes?: string | null },
): Promise<ClaimLine> {
  return patch<ClaimLine>(`/cases/${caseId}/claim-lines/${lineId}`, { version, ...input });
}

export function deleteClaimLine(caseId: string, lineId: string, version: number): Promise<void> {
  return del(`/cases/${caseId}/claim-lines/${lineId}`, { version });
}
