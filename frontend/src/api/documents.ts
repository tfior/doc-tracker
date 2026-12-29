/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { get, post, patch, del, type Items } from './client';

export interface PhaseStatus {
  id: string;
  label: string;
  phase: string;
  progress_bucket: string;
}

/** A user named in a response. */
export interface UserRef {
  id: string;
  name: string;
}

/** The stages a Document in the packet can be waiting on, earliest first. */
export type Stage = 'official_copy' | 'amendment' | 'apostille' | 'translation' | 'details_check';

/** Whether a Document in the packet is ready to submit, and if not, why. */
export interface Readiness {
  status: 'ready' | 'in_progress' | 'not_started';
  /** Set exactly when the Document is on the case's outstanding list. */
  waiting_on: Stage | null;
  waiting_since: string | null;
  waiting_days: number | null;
  reasons: string[];
}

/** Whom a document records details of, relative to its subject. */
export type RecordedRole = 'subject' | 'father' | 'mother' | 'spouse' | 'spouse_father' | 'spouse_mother';

/** The first and last birth dates a recorded age allows. */
export interface BirthWindow {
  earliest: string;
  latest: string;
}

/** What a document records about one individual, exactly as written. */
export interface IndividualInput {
  name: string | null;
  birth_date: string | null;
  age: number | null;
  birth_place: string | null;
}

export interface Individual extends IndividualInput {
  /** Null without an age, or without an exact date to count it from. */
  birth_window: BirthWindow | null;
}

export interface Document {
  id: string;
  case_id: string;
  person_id: string;
  life_event_id: string | null;
  document_type: string;
  title: string;
  issuing_authority: string | null;
  issue_date: string | null;
  registration_date: string | null;
  /** The date of its own event, as the document gives it. */
  recorded_event_date: string | null;
  /** The date of its person's marriage, when it is not the marriage certificate. */
  recorded_marriage_date: string | null;
  /** Null for anyone it records nothing about. */
  recorded: Record<RecordedRole, Individual | null>;
  details_checked: boolean;
  details_checked_at: string | null;
  details_checked_by: UserRef | null;
  for_submission: boolean;
  notes: string | null;
  official_copy_status: PhaseStatus;
  official_copy_status_since: string;
  official_copy_reference: string | null;
  amendment_status: PhaseStatus;
  amendment_status_since: string;
  amendment_reference: string | null;
  apostille_status: PhaseStatus;
  apostille_status_since: string;
  apostille_reference: string | null;
  translation_status: PhaseStatus;
  translation_status_since: string;
  translation_reference: string | null;
  needed: boolean;
  /** Null for a Document outside the packet: not needed, or not for submission. */
  readiness: Readiness | null;
  official_copy_days_in_status: number;
  amendment_days_in_status: number;
  apostille_days_in_status: number;
  translation_days_in_status: number;
  /** Null unless the issue date is a full date. */
  copy_age_days: number | null;
  /** The only applications it is for. Empty means every one that needs it. */
  limited_to_application_ids: string[];
  /** The applications it is part of, each of which needs its own copy. */
  used_by_application_ids: string[];
  copies_required: number;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface DocumentStatus {
  id: string;
  label: string;
  phase: string;
  is_system: boolean;
  progress_bucket: string;
}

export interface DocumentInput {
  /** Moving a document to another person without naming an event ungroups it. */
  person_id?: string;
  life_event_id?: string | null;
  title?: string;
  document_type?: string;
  issuing_authority?: string | null;
  issue_date?: string | null;
  registration_date?: string | null;
  recorded_event_date?: string | null;
  recorded_marriage_date?: string | null;
  /** Each one sent replaces everything recorded about them; null clears them. */
  recorded?: Partial<Record<RecordedRole, IndividualInput | null>>;
  notes?: string | null;
  /** Sending true with a changed recorded detail records a new check; changing one without it clears the check. */
  details_checked?: boolean;
  for_submission?: boolean;
  limited_to_application_ids?: string[];
  official_copy_status_id?: string;
  amendment_status_id?: string;
  apostille_status_id?: string;
  translation_status_id?: string;
  /** Sent only to correct the date; a status change otherwise dates itself. */
  official_copy_status_since?: string | null;
  amendment_status_since?: string | null;
  apostille_status_since?: string | null;
  translation_status_since?: string | null;
  official_copy_reference?: string | null;
  amendment_reference?: string | null;
  apostille_reference?: string | null;
  translation_reference?: string | null;
}

export function listDocuments(caseId: string): Promise<Items<Document>> {
  return get<Items<Document>>(`/cases/${caseId}/documents`);
}

export function listDocumentStatuses(): Promise<DocumentStatus[]> {
  return get<DocumentStatus[]>('/document-statuses');
}

export function createDocument(caseId: string, input: DocumentInput): Promise<Document> {
  return post<Document>(`/cases/${caseId}/documents`, input);
}

export function updateDocument(caseId: string, docId: string, version: number, input: DocumentInput): Promise<Document> {
  return patch<Document>(`/cases/${caseId}/documents/${docId}`, { version, ...input });
}

export function deleteDocument(caseId: string, docId: string, version: number): Promise<void> {
  return del(`/cases/${caseId}/documents/${docId}`, { version });
}
