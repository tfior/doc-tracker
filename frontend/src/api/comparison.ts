/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { get } from './client';
import type { QualifiedDate } from './dates';
import type { Individual, RecordedRole } from './documents';

/** One individual on a row, with the role they are saved under. */
export interface ComparisonCell {
  role: RecordedRole;
  recorded: Individual | null;
}

/** What one document records, seen from the side of its group's person. */
export interface ComparisonRow {
  document_id: string;
  title: string;
  document_type: string;
  version: number;
  details_checked: boolean;
  /** The date of its own event, as the document gives it. */
  event_date: string | null;
  /** True for the certificate that proves its own event's date. */
  event_date_is_reference: boolean;
  /** True for the certificate that proves the person's birth. */
  birth_date_is_reference: boolean;
  marriage_date: string | null;
  life_event: {
    id: string;
    event_type: string;
    date: QualifiedDate | null;
    version: number;
    /** True when the event's date is missing or disagrees with the document's. */
    date_differs: boolean;
  } | null;
  person: ComparisonCell;
  father: ComparisonCell;
  mother: ComparisonCell;
  spouse: ComparisonCell;
}

/** A parent or spouse, as their own birth certificate records them. */
export interface ComparisonRelative {
  relation: 'parent' | 'spouse';
  person_id: string;
  name: string;
  recorded: Individual;
}

export interface ComparisonGroup {
  person_id: string;
  name: string;
  relatives: ComparisonRelative[];
  documents: ComparisonRow[];
}

/** Whose documents to compare: everyone on a claim line, or in an application. */
export interface ComparisonFilter {
  by: 'claim_line_id' | 'application_id';
  id: string;
}

export function getComparison(caseId: string, filter: ComparisonFilter): Promise<{ people: ComparisonGroup[] }> {
  return get<{ people: ComparisonGroup[] }>(`/cases/${caseId}/comparison`, { [filter.by]: filter.id });
}
