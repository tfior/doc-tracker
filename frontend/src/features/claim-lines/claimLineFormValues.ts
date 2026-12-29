/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { ClaimLine } from '../../api/claimlines';

export interface ClaimLineFormValues {
  applicant_person_id: string;
  root_person_id: string;
  /** The path chosen, when there is more than one; otherwise null. */
  path: string[] | null;
  status: string;
  notes: string;
}

export function claimLineFormValues(line: ClaimLine | null): ClaimLineFormValues {
  return {
    applicant_person_id: line?.applicant_person_id ?? '',
    root_person_id: line?.root_person_id ?? '',
    path: line?.path ?? null,
    status: line?.status ?? 'not_yet_researched',
    notes: line?.notes ?? '',
  };
}
