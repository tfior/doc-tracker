/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { ComparisonRow } from '../../api/comparison';
import type { Document, DocumentInput, Individual, IndividualInput } from '../../api/documents';
import { formatShortDate, parseTypedDate } from '../../lib/dates';

// What can be typed into a comparison row, how it is read, and the save it
// makes. The server has the final say on what is valid.

type Who = 'person' | 'father' | 'mother' | 'spouse';
type DateField = 'event_date' | 'marriage_date';

/** One value that can be typed: a date of the document, or a detail of someone on it. */
export type Field = DateField | `${Who}.${'name' | 'born' | 'place'}`;

export const FIELD_LABELS: Record<Field, string> = {
  event_date: 'Event date',
  marriage_date: 'Married (if given)',
  'person.name': 'Name',
  'person.born': 'Born / age',
  'person.place': 'Birth place',
  'father.name': 'Name',
  'father.born': 'Born / age',
  'father.place': 'Birth place',
  'mother.name': 'Name',
  'mother.born': 'Born / age',
  'mother.place': 'Birth place',
  'spouse.name': 'Name',
  'spouse.born': 'Born / age',
  'spouse.place': 'Birth place',
};

/** The text typed so far in a row, by field. A field not in it is as saved. */
export type Draft = Partial<Record<Field, string>>;

/** A row's unsaved changes. */
export interface Pending {
  /** The row as it was at the first change, so a change someone else saves
   * since then is reported as a conflict and not overwritten. */
  base: ComparisonRow;
  draft: Draft;
  /** Set when the check was ticked or unticked after the last typed change. */
  checked?: boolean;
}

/** What a row's unsaved changes amount to. */
export interface RowEdits {
  /** The row as it will be once saved, leaving out anything not understood. */
  row: ComparisonRow;
  checked: boolean;
  input: DocumentInput;
  errors: Partial<Record<Field, string>>;
  /** False when saving would change nothing. */
  changed: boolean;
}

const NOBODY: IndividualInput = { name: null, birth_date: null, age: null, birth_place: null };

/** A field's value as text, as someone would type it. */
export function fieldText(row: ComparisonRow, field: Field): string {
  if (field === 'event_date' || field === 'marriage_date') {
    const date = row[field];
    return date ? formatShortDate(date) : '';
  }
  const [who, part] = field.split('.') as [Who, string];
  const recorded = row[who].recorded;
  switch (part) {
    case 'name': return recorded?.name ?? '';
    case 'place': return recorded?.birth_place ?? '';
    default: return bornText(recorded?.birth_date ?? null, recorded?.age ?? null);
  }
}

/**
 * Puts typed text into a row's unsaved changes. On a birth certificate the
 * event date is the subject's birth date, so typing either changes both.
 */
export function typeInto(pending: Pending, field: Field, text: string): Pending {
  const { base } = pending;
  // Typing clears a tick made before it.
  const next: Pending = { base, draft: { ...pending.draft, [field]: text } };
  const oneDate = base.document_type === 'birth_certificate' && base.person.role === 'subject';
  if (!oneDate || (field !== 'event_date' && field !== 'person.born')) return next;

  if (field === 'event_date') {
    const read = readDate(text);
    if ('error' in read) return next;
    const age = readEdits(pending).row.person.recorded?.age ?? null;
    next.draft['person.born'] = bornText(read.value, age);
  } else {
    const read = readBorn(text);
    if ('error' in read) return next;
    next.draft.event_date = read.birth_date ? formatShortDate(read.birth_date) : '';
  }
  return next;
}

function bornText(birthDate: string | null, age: number | null): string {
  return [birthDate && formatShortDate(birthDate), age].filter((x) => x !== null).join(', ');
}

/** Reads what was typed into a row's cells. */
export function readEdits({ base, draft, checked }: Pending): RowEdits {
  const row = { ...base };
  const input: DocumentInput = {};
  const errors: RowEdits['errors'] = {};

  for (const field of ['event_date', 'marriage_date'] as const) {
    const text = draft[field];
    if (text === undefined) continue;
    const read = readDate(text);
    if ('error' in read) {
      errors[field] = read.error;
    } else if (read.value !== base[field]) {
      row[field] = read.value;
      input[field === 'event_date' ? 'recorded_event_date' : 'recorded_marriage_date'] = read.value;
    }
  }

  for (const who of ['person', 'father', 'mother', 'spouse'] as const) {
    const was = base[who].recorded;
    const { name, birth_date, age, birth_place } = was ?? NOBODY;
    const now: IndividualInput = { name, birth_date, age, birth_place };
    const [typedName, typedBorn, typedPlace] = [draft[`${who}.name`], draft[`${who}.born`], draft[`${who}.place`]];
    if (typedName !== undefined) now.name = typedName.trim() || null;
    if (typedPlace !== undefined) now.birth_place = typedPlace.trim() || null;
    if (typedBorn !== undefined) {
      const read = readBorn(typedBorn);
      if ('error' in read) errors[`${who}.born`] = read.error;
      else Object.assign(now, read);
    }
    if (now.name === name && now.birth_date === birth_date && now.age === age && now.birth_place === birth_place) continue;

    const blank = Object.values(now).every((v) => v === null);
    input.recorded = { ...input.recorded, [base[who].role]: blank ? null : now };
    const recorded: Individual = { ...now, birth_window: now.age === age ? was?.birth_window ?? null : null };
    row[who] = { ...base[who], recorded: blank ? null : recorded };
  }

  // The server counts birth windows from the event date, so they are left out
  // until it has.
  if ('recorded_event_date' in input) {
    for (const who of ['person', 'father', 'mother', 'spouse'] as const) {
      const recorded = row[who].recorded;
      if (recorded) row[who] = { ...row[who], recorded: { ...recorded, birth_window: null } };
    }
  }

  // A changed detail clears the check unless it is ticked again.
  const detailsChanged = Object.keys(input).length > 0;
  const isChecked = checked ?? (detailsChanged ? false : base.details_checked);
  const checkChanged = isChecked !== base.details_checked;
  if (checkChanged || (detailsChanged && isChecked)) input.details_checked = isChecked;

  return { row, checked: isChecked, input, errors, changed: detailsChanged || checkChanged };
}

function readDate(text: string): { value: string | null } | { error: string } {
  return text.trim() === '' ? { value: null } : parseTypedDate(text);
}

/** Reads a birth date, an age, or both with a comma between: "4 Mar 1921, 25". */
function readBorn(text: string): { birth_date: string | null; age: number | null } | { error: string } {
  const typed = text.trim();
  if (typed === '') return { birth_date: null, age: null };
  if (/^\d{1,3}$/.test(typed)) return readAge(typed, null);

  // The whole text comes first, because a date can have a comma of its own.
  const whole = parseTypedDate(typed);
  if ('value' in whole) return { birth_date: whole.value, age: null };
  const both = /^(.+),\s*(\d{1,3})$/.exec(typed);
  if (both) {
    const date = parseTypedDate(both[1]);
    return 'error' in date ? date : readAge(both[2], date.value);
  }
  if (/\d[/.-]\d/.test(typed) || /[a-z]/i.test(typed) && /\d{4}/.test(typed)) return whole;
  return { error: 'Type an age such as 25, a date such as 4 Mar 1921, or both: 4 Mar 1921, 25.' };
}

function readAge(text: string, birth_date: string | null) {
  const age = Number(text);
  return age > 150 ? { error: 'Enter an age between 0 and 150.' } : { birth_date, age };
}

/** A row brought up to date with its document as just saved. */
export function savedRow(row: ComparisonRow, doc: Document): ComparisonRow {
  const cell = ({ role }: ComparisonRow['person']) => ({ role, recorded: doc.recorded[role] });
  return {
    ...row,
    version: doc.version,
    details_checked: doc.details_checked,
    event_date: doc.recorded_event_date,
    marriage_date: doc.recorded_marriage_date,
    // Whether the event still agrees is for the server to say when it reloads.
    life_event: row.life_event && doc.recorded_event_date !== row.event_date
      ? { ...row.life_event, date_differs: false } : row.life_event,
    person: cell(row.person),
    father: cell(row.father),
    mother: cell(row.mother),
    spouse: cell(row.spouse),
  };
}
