/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { Application, ApplicationInput } from '../../api/applications';

// Field values as typed. Blank text stands for "none".
export interface ApplicationFormValues {
  name: string;
  venue_type: string;
  venue: string;
  notes: string;
  applicant_person_ids: string[];
}

export function applicationFormValues(app: Application | null): ApplicationFormValues {
  return {
    name: app?.name ?? '',
    venue_type: app?.venue_type ?? '',
    venue: app?.venue ?? '',
    notes: app?.notes ?? '',
    applicant_person_ids: app?.applicants.map((a) => a.person_id) ?? [],
  };
}

export function applicationInput(v: ApplicationFormValues): ApplicationInput {
  return { ...v, venue: v.venue.trim() || null, notes: v.notes.trim() || null };
}
