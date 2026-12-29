/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { get, post, patch, del, type Items } from './client';
import type { UserRef } from './documents';

export type ApplicationStatus = 'preparing' | 'ready_for_review' | 'ready_for_submission';

export interface Applicant {
  person_id: string;
  name: string;
  in_trash: boolean;
  /** The claim line they claim through: the one to the case's pursued root ancestor. */
  claim_line: { id: string; status: string; path: string[] } | null;
}

/** One reason a sign-off ended, naming the applicant or document as it was then. */
export interface EndReason {
  code: string;
  name?: string;
  /** A claim line's new status. */
  status?: string;
}

export interface SignOff {
  id: string;
  signed_off_by: UserRef;
  signed_off_at: string;
  note: string | null;
  /** Null while the sign-off stands. */
  ended_at: string | null;
  ended_by: UserRef | null;
  end_reasons: EndReason[];
}

export interface Application {
  id: string;
  case_id: string;
  name: string;
  venue_type: string;
  venue: string | null;
  notes: string | null;
  applicants: Applicant[];
  /** The current sign-off, or the last one that ended. */
  sign_off: SignOff | null;
  status: ApplicationStatus;
  /** In packet order. */
  document_ids: string[];
  documents_ready: number;
  documents_total: number;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface ApplicationInput {
  name: string;
  venue_type: string;
  venue: string | null;
  notes: string | null;
  /** The full list of applicants: what is sent replaces the current one. */
  applicant_person_ids: string[];
}

export function listApplications(caseId: string): Promise<Items<Application>> {
  return get<Items<Application>>(`/cases/${caseId}/applications`);
}

export function createApplication(caseId: string, input: ApplicationInput): Promise<Application> {
  return post<Application>(`/cases/${caseId}/applications`, input);
}

export function updateApplication(
  caseId: string, id: string, version: number, input: Partial<ApplicationInput>,
): Promise<Application> {
  return patch<Application>(`/cases/${caseId}/applications/${id}`, { version, ...input });
}

/** Permanent: applications do not go to the trash. */
export function deleteApplication(caseId: string, id: string, version: number): Promise<void> {
  return del(`/cases/${caseId}/applications/${id}`, { version });
}

export function signOffApplication(caseId: string, id: string, version: number, note: string | null): Promise<Application> {
  return post<Application>(`/cases/${caseId}/applications/${id}/sign-off`, { version, note });
}

export function withdrawSignOff(caseId: string, id: string, version: number): Promise<Application> {
  return post<Application>(`/cases/${caseId}/applications/${id}/withdraw-sign-off`, { version });
}
