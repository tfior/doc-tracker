/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { Document, DocumentInput, RecordedRole } from '../../api/documents';
import { PHASES, phaseReferenceField, phaseSinceField, phaseStatus, phaseStatusField, type Phase } from './options';
import { RECORDED_ROLES, individualInput, individualValues, type IndividualValues } from './recorded';
import { changedFields } from '../../lib/changes';
import { dateParts, localDay, partialDate, startOfLocalDay, type DateParts } from '../../lib/dates';

/** One phase as typed: its status, the local day it entered it, and its reference. */
export interface PhaseValues {
  status_id: string;
  since: string;
  /** True while the since date differs from the saved one; only then is it sent. */
  since_edited: boolean;
  reference: string;
}

// Field values as typed. Blank text stands for "none", as does a date with no year.
export interface DocumentFormValues {
  person_id: string;
  life_event_id: string;
  document_type: string;
  title: string;
  issuing_authority: string;
  issue_date: DateParts;
  registration_date: DateParts;
  recorded_event_date: DateParts;
  recorded_marriage_date: DateParts;
  recorded: Record<RecordedRole, IndividualValues>;
  notes: string;
  details_checked: boolean;
  for_submission: boolean;
  limited_to_application_ids: string[];
  phases: Record<Phase, PhaseValues>;
}

/** The fields the details check attests to. Editing one clears the check in the form. */
export const RECORDED_FIELDS = [
  'recorded_event_date', 'recorded_marriage_date', 'recorded',
] as const satisfies readonly (keyof DocumentFormValues)[];

/**
 * On a birth certificate the event date is the subject's birth date, so the
 * form has one field for both and keeps the two the same.
 */
export function withOneBirthDate(v: DocumentFormValues): DocumentFormValues {
  if (v.document_type !== 'birth_certificate') return v;
  return {
    ...v, recorded: { ...v.recorded, subject: { ...v.recorded.subject, birth_date: v.recorded_event_date } },
  };
}

function byRole<T>(value: (role: RecordedRole) => T): Record<RecordedRole, T> {
  return Object.fromEntries(RECORDED_ROLES.map((role) => [role, value(role)])) as Record<RecordedRole, T>;
}

function phaseValues(doc: Document | null): Record<Phase, PhaseValues> {
  return Object.fromEntries(PHASES.map((phase) => [phase, {
    status_id: doc ? phaseStatus(doc, phase).id : '',
    since: doc ? localDay(doc[phaseSinceField(phase)]) : '',
    since_edited: false,
    reference: doc?.[phaseReferenceField(phase)] ?? '',
  }])) as Record<Phase, PhaseValues>;
}

export function documentFormValues(
  doc: Document | null,
  defaults: { personId?: string; lifeEventId?: string } = {},
): DocumentFormValues {
  return {
    person_id: doc?.person_id ?? defaults.personId ?? '',
    life_event_id: doc ? (doc.life_event_id ?? '') : (defaults.lifeEventId ?? ''),
    document_type: doc?.document_type ?? '',
    title: doc?.title ?? '',
    issuing_authority: doc?.issuing_authority ?? '',
    issue_date: dateParts(doc?.issue_date),
    registration_date: dateParts(doc?.registration_date),
    recorded_event_date: dateParts(doc?.recorded_event_date),
    recorded_marriage_date: dateParts(doc?.recorded_marriage_date),
    recorded: byRole((role) => individualValues(doc?.recorded[role])),
    notes: doc?.notes ?? '',
    details_checked: doc?.details_checked ?? false,
    for_submission: doc?.for_submission ?? true,
    limited_to_application_ids: doc?.limited_to_application_ids ?? [],
    phases: phaseValues(doc),
  };
}

/**
 * The request body for the values. A new document takes its phases from the
 * server. A since date is sent only when the user corrected it, so a status
 * change the user did not date is dated by the server.
 */
export function documentInput(v: DocumentFormValues, isNew: boolean): DocumentInput {
  const input: DocumentInput = {
    person_id: v.person_id,
    life_event_id: v.life_event_id || null,
    document_type: v.document_type,
    title: v.title,
    issuing_authority: v.issuing_authority || null,
    issue_date: partialDate(v.issue_date),
    registration_date: partialDate(v.registration_date),
    recorded_event_date: partialDate(v.recorded_event_date),
    recorded_marriage_date: partialDate(v.recorded_marriage_date),
    recorded: byRole((role) => individualInput(v.recorded[role])),
    notes: v.notes || null,
    details_checked: v.details_checked,
    for_submission: v.for_submission,
    limited_to_application_ids: v.limited_to_application_ids,
  };
  if (!isNew) {
    for (const phase of PHASES) {
      const p = v.phases[phase];
      input[phaseStatusField(phase)] = p.status_id;
      input[phaseReferenceField(phase)] = p.reference.trim() || null;
      if (p.since_edited) {
        // A cleared date is sent as null, which the server refuses with a field error.
        input[phaseSinceField(phase)] = p.since ? startOfLocalDay(p.since) : null;
      }
    }
  }
  return input;
}

/**
 * The parts of a request body that differ from the saved document. Recorded
 * individuals are compared one by one, so only those edited are sent.
 */
export function changedDocumentInput(before: DocumentInput, after: DocumentInput): DocumentInput {
  const input = changedFields(before, after);
  if (input.recorded) input.recorded = changedFields(before.recorded!, after.recorded!);
  return input;
}
