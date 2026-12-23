/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { Case, CaseInput } from '../../api/cases';

export interface CaseFormValues {
  title: string;
  status: string;
  notes: string;
}

export function caseFormValues(c: Case | null): CaseFormValues {
  return { title: c?.title ?? '', status: c?.status ?? 'in_progress', notes: c?.notes ?? '' };
}

export function caseInput(v: CaseFormValues): CaseInput {
  return { title: v.title, status: v.status, notes: v.notes.trim() || null };
}
