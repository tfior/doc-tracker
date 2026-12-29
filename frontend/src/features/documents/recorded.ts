/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

// What a document records about its subject, their parents and spouse, as typed
// in a form. The rules and the birth windows are the server's.

import type { BirthWindow, Individual, IndividualInput, RecordedRole } from '../../api/documents';
import { dateParts, formatPartialDate, partialDate, type DateParts } from '../../lib/dates';

/** One individual as typed. Blank stands for "not recorded". */
export interface IndividualValues {
  name: string;
  birth_date: DateParts;
  age: string;
  birth_place: string;
}

/** Everyone a document describes. The spouse's parents belong to shared marriages only. */
export const OWN_ROLES: RecordedRole[] = ['subject', 'father', 'mother', 'spouse'];
export const SPOUSE_PARENT_ROLES: RecordedRole[] = ['spouse_father', 'spouse_mother'];
export const RECORDED_ROLES: RecordedRole[] = [...OWN_ROLES, ...SPOUSE_PARENT_ROLES];

export function individualValues(i: Individual | null | undefined): IndividualValues {
  return {
    name: i?.name ?? '',
    birth_date: dateParts(i?.birth_date),
    age: i?.age?.toString() ?? '',
    birth_place: i?.birth_place ?? '',
  };
}

/** What to send for an individual; null when nothing is recorded about them. */
export function individualInput(v: IndividualValues): IndividualInput | null {
  const input = {
    name: v.name.trim() || null,
    birth_date: partialDate(v.birth_date),
    age: v.age === '' ? null : Number(v.age),
    birth_place: v.birth_place.trim() || null,
  };
  return Object.values(input).some((x) => x !== null) ? input : null;
}

/** The births an age allows, for example "7 June 1920 – 6 June 1921". */
export function birthWindowText(w: BirthWindow): string {
  return `${formatPartialDate(w.earliest)} – ${formatPartialDate(w.latest)}`;
}
