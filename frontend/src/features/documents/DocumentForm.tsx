/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { Stack, Group, TextInput, Select, MultiSelect, Checkbox, Divider } from '@mantine/core';
import type { Application } from '../../api/applications';
import type { Document, DocumentStatus, RecordedRole } from '../../api/documents';
import { isEventOf, type LifeEvent } from '../../api/lifeevents';
import type { Person } from '../../api/people';
import PartialDateInput from '../../components/PartialDateInput';
import ErrorMessage from '../../components/ErrorMessage';
import FormButtons from '../../components/FormButtons';
import FormFields from '../../components/FormFields';
import { RECORDED_FIELDS, withOneBirthDate, type DocumentFormValues, type PhaseValues } from './documentFormValues';
import RecordedIndividualFields from './RecordedIndividualFields';
import { OWN_ROLES, RECORDED_ROLES } from './recorded';
import { fieldErrors } from '../../lib/errors';
import { formatQualifiedDate, formatTimestampDate, localDay, partialDate } from '../../lib/dates';
import { personName, personOptions } from '../people/personName';
import { eventTypeLabel } from '../life-events/options';
import {
  DOC_TYPE_OPTIONS, PHASES, PHASE_LABELS, type Phase,
  phaseReferenceField, phaseSinceField, phaseStatusField, phaseStatusOptions,
} from './options';

const SHOWN_FIELDS: string[] = [
  'person_id', 'life_event_id', 'document_type', 'title', 'issuing_authority', 'issue_date',
  'registration_date', 'recorded_event_date', 'recorded_marriage_date', 'notes', 'details_checked', 'for_submission', 'limited_to_application_ids',
  ...PHASES.flatMap((p) => [phaseStatusField(p), phaseSinceField(p), phaseReferenceField(p)]),
];

interface DocumentFormProps {
  initial: DocumentFormValues;
  /** Who checked the details, and when, as saved; null when unchecked or new. */
  checked: { by: string | null; at: string } | null;
  isNew: boolean;
  /** The document as saved, for what the server derives from it; null when new. */
  saved: Document | null;
  /** Shows the record without letting it be changed. */
  readOnly: boolean;
  people: Person[];
  lifeEvents: LifeEvent[];
  statuses: DocumentStatus[];
  applications: Application[];
  /** How many copies it needs and for which applications, as saved; null when new. */
  copies: string | null;
  /** Hides the person field; the document stays with its person. */
  hidePerson: boolean;
  /** Hides the life event field; the document stays with its event. */
  hideLifeEvent: boolean;
  saving: boolean;
  error: unknown;
  onSubmit: (values: DocumentFormValues) => void;
  onCancel: () => void;
  onReload: () => Promise<void>;
}

export default function DocumentForm({
  initial, checked, isNew, saved, readOnly, people, lifeEvents, statuses, applications, copies, hidePerson, hideLifeEvent,
  saving, error, onSubmit, onCancel, onReload,
}: DocumentFormProps) {
  const [values, setValues] = useState(initial);
  const errors = fieldErrors(error);

  function set<K extends keyof DocumentFormValues>(key: K, value: DocumentFormValues[K]) {
    setValues((prev) => ({ ...prev, [key]: value }));
  }

  // The check covers the recorded details, so editing one clears it; the user
  // ticks it again once they have compared the new value with the scan.
  // Putting every detail back as it was restores the saved check.
  function setRecorded<K extends typeof RECORDED_FIELDS[number]>(key: K, value: DocumentFormValues[K]) {
    setValues((prev) => afterRecordedEdit({ ...prev, [key]: value }));
  }

  function afterRecordedEdit(edited: DocumentFormValues): DocumentFormValues {
    const next = withOneBirthDate(edited);
    const unchanged = RECORDED_FIELDS.every((f) => JSON.stringify(next[f]) === JSON.stringify(initial[f]));
    return { ...next, details_checked: unchanged ? initial.details_checked : false };
  }

  // A document that becomes a birth certificate has one date for the event and
  // the birth. The birth date fills it when there is no event date.
  function setType(documentType: string) {
    setValues((prev) => {
      const next = { ...prev, document_type: documentType };
      if (documentType !== 'birth_certificate') return next;
      return afterRecordedEdit({
        ...next,
        recorded_event_date: partialDate(prev.recorded_event_date) === null
          ? prev.recorded.subject.birth_date : prev.recorded_event_date,
      });
    });
  }

  // A status change is dated today, which the server records unless the user
  // corrects the date.
  function setPhase(phase: Phase, change: Partial<PhaseValues>) {
    setValues((prev) => {
      const p = { ...prev.phases[phase], ...change };
      if (change.status_id !== undefined && change.since === undefined && !p.since_edited) {
        p.since = change.status_id === initial.phases[phase].status_id
          ? initial.phases[phase].since
          : localDay(new Date());
      }
      return { ...prev, phases: { ...prev.phases, [phase]: p } };
    });
  }
  const today = localDay(new Date());
  const recordedChanged = RECORDED_FIELDS.some((f) => JSON.stringify(values[f]) !== JSON.stringify(initial[f]));

  // A document's life event must belong to its person, so changing the person
  // clears an event that belongs to someone else.
  function setPerson(personId: string) {
    setValues((prev) => {
      const eventStillFits = lifeEvents.some((le) => le.id === prev.life_event_id && le.person_id === personId);
      return { ...prev, person_id: personId, life_event_id: eventStillFits ? prev.life_event_id : '' };
    });
  }

  // A document belongs to its life event's person. A shared marriage is one of
  // both spouses' events, so choosing it from the other spouse gives the
  // document the marriage's person.
  function setLifeEvent(eventId: string) {
    const le = lifeEvents.find((le) => le.id === eventId);
    const ungrouped = hidePerson ? initial.person_id : undefined;
    setValues((prev) => ({ ...prev, life_event_id: eventId, person_id: le?.person_id ?? ungrouped ?? prev.person_id }));
  }

  // With the person hidden, the form is opened from that person, whose events
  // stay on offer even after a shared marriage changes the document's person.
  const eventsOf = hidePerson ? initial.person_id : values.person_id;
  const lifeEventOptions = [
    { value: '', label: 'None (ungrouped)' },
    ...lifeEvents
      .filter((le) => isEventOf(le, eventsOf) || le.id === values.life_event_id)
      .map((le) => ({
        value: le.id,
        label: `${eventTypeLabel(le.event_type)}${le.event_date ? ` — ${formatQualifiedDate(le.event_date)}` : ''}`,
      })),
  ];

  // A marriage between two people in the case describes both sides, so each is
  // named; any other document describes one person and those around them.
  const event = lifeEvents.find((le) => le.id === values.life_event_id);
  const shared = event?.spouse_person_id ? { spouse: personName(event.spouse_person_id, people) } : null;
  const roles = shared ? RECORDED_ROLES : OWN_ROLES;
  const subject = values.person_id ? personName(values.person_id, people) : 'Person';
  const roleLabels: Record<RecordedRole, string> = {
    subject,
    father: shared ? `Father of ${subject}` : 'Father',
    mother: shared ? `Mother of ${subject}` : 'Mother',
    spouse: shared ? shared.spouse : 'Spouse',
    spouse_father: `Father of ${shared?.spouse}`,
    spouse_mother: `Mother of ${shared?.spouse}`,
  };
  // Anything typed for the spouse's parents is dropped once the document is no
  // longer under a shared marriage, since the fields are not on show.
  function submit() {
    const { spouse_father, spouse_mother } = initial.recorded;
    onSubmit(shared ? values : { ...values, recorded: { ...values.recorded, spouse_father, spouse_mother } });
  }
  // On a marriage certificate the event date is the marriage date. A marriage
  // date already recorded stays on show, so it can be seen and cleared.
  const showMarriageDate = values.document_type !== 'marriage_certificate'
    || initial.recorded_marriage_date.year !== '' || values.recorded_marriage_date.year !== '';
  const isBirthCertificate = values.document_type === 'birth_certificate';
  // The saved birth windows stand only while the dates they count from do.
  const sameDates = values.life_event_id === initial.life_event_id
    && JSON.stringify(values.recorded_event_date) === JSON.stringify(initial.recorded_event_date);

  return (
    <Stack>
      <FormFields readOnly={readOnly}>
        {!hidePerson && (
          <Select
            label="Person"
            data={personOptions(people)}
            value={values.person_id}
            onChange={(v) => setPerson(v ?? '')}
            error={errors.person_id}
            searchable
            required
          />
        )}
        <Group grow align="flex-start">
          <Select
            label="Type"
            data={DOC_TYPE_OPTIONS}
            value={values.document_type}
            onChange={(v) => setType(v ?? '')}
            error={errors.document_type}
            required
          />
          <TextInput
            label="Title"
            value={values.title}
            onChange={(e) => set('title', e.currentTarget.value)}
            error={errors.title}
            required
          />
        </Group>

        {!hideLifeEvent && (
          <Select
            label="Life Event"
            description="Optional — groups this document under one of the person's events"
            data={lifeEventOptions}
            value={values.life_event_id}
            onChange={(v) => setLifeEvent(v ?? '')}
            error={errors.life_event_id}
            disabled={!values.person_id}
          />
        )}

        <Divider label="Document details" labelPosition="left" />
        <TextInput
          label="Issuing Authority"
          value={values.issuing_authority}
          onChange={(e) => set('issuing_authority', e.currentTarget.value)}
          error={errors.issuing_authority}
        />
        <Group align="flex-start">
          <PartialDateInput
            label="Issue Date"
            value={values.issue_date}
            onChange={(v) => set('issue_date', v)}
            error={errors.issue_date}
          />
          <PartialDateInput
            label="Registration Date"
            value={values.registration_date}
            onChange={(v) => set('registration_date', v)}
            error={errors.registration_date}
          />
        </Group>

        <Divider label="As recorded in document" labelPosition="left" />
        <Group align="flex-start">
          <PartialDateInput
            label={isBirthCertificate ? 'Date of Birth' : 'Event Date'}
            value={values.recorded_event_date}
            onChange={(v) => setRecorded('recorded_event_date', v)}
            error={errors.recorded_event_date}
          />
          {showMarriageDate && (
            <PartialDateInput
              label="Date of Marriage"
              value={values.recorded_marriage_date}
              onChange={(v) => setRecorded('recorded_marriage_date', v)}
              error={errors.recorded_marriage_date}
            />
          )}
        </Group>
        {roles.map((role) => (
          <RecordedIndividualFields
            key={role}
            role={role}
            hideBirthDate={isBirthCertificate && role === 'subject'}
            label={roleLabels[role]}
            value={values.recorded[role]}
            onChange={(v) => setRecorded('recorded', { ...values.recorded, [role]: v })}
            birthWindow={sameDates && values.recorded[role].age === initial.recorded[role].age
              ? saved?.recorded[role]?.birth_window ?? null : null}
            errors={errors}
          />
        ))}

        {!isNew && (
          <>
            <Divider label="Collection status" labelPosition="left" />
            {PHASES.map((phase) => (
              <Group key={phase} grow align="flex-start">
                <Select
                  label={PHASE_LABELS[phase]}
                  data={phaseStatusOptions(statuses, phase)}
                  value={values.phases[phase].status_id}
                  onChange={(v) => v && setPhase(phase, { status_id: v })}
                  error={errors[phaseStatusField(phase)]}
                />
                <TextInput
                  type="date"
                  label="Since"
                  max={today}
                  value={values.phases[phase].since}
                  onChange={(e) => setPhase(phase, {
                    since: e.currentTarget.value,
                    since_edited: e.currentTarget.value !== initial.phases[phase].since,
                  })}
                  error={errors[phaseSinceField(phase)]}
                />
                <TextInput
                  label="Reference"
                  placeholder="Order or case number"
                  value={values.phases[phase].reference}
                  onChange={(e) => setPhase(phase, { reference: e.currentTarget.value })}
                  error={errors[phaseReferenceField(phase)]}
                />
              </Group>
            ))}
          </>
        )}

        <Divider label="Notes & checks" labelPosition="left" />
        <TextInput
          label="Notes"
          value={values.notes}
          onChange={(e) => set('notes', e.currentTarget.value)}
          error={errors.notes}
        />
        <Checkbox
          label="Details checked against scan"
          description={checkedDescription(values.details_checked, initial.details_checked, recordedChanged, checked)}
          checked={values.details_checked}
          onChange={(e) => set('details_checked', e.currentTarget.checked)}
          error={errors.details_checked}
        />
        <Checkbox
          label="For submission"
          description="Part of the documents submitted with an application"
          checked={values.for_submission}
          onChange={(e) => set('for_submission', e.currentTarget.checked)}
          error={errors.for_submission}
        />
        {applications.length > 0 && (
          <MultiSelect
            label="Only for these applications"
            description={`Leave empty to use it in every application that needs it.${copies ? ` As saved: ${copies}.` : ''}`}
            data={applications.map((a) => ({ value: a.id, label: a.name }))}
            value={values.limited_to_application_ids}
            onChange={(v) => set('limited_to_application_ids', v)}
            error={errors.limited_to_application_ids}
          />
        )}
      </FormFields>
      <ErrorMessage
        error={error}
        shownFields={[...SHOWN_FIELDS, ...roles.map((role) => `recorded.${role}`)].filter((f) =>
          !(hidePerson && f === 'person_id') && !(hideLifeEvent && f === 'life_event_id')
          && !(applications.length === 0 && f === 'limited_to_application_ids'))}
        onReload={onReload}
      />
      <FormButtons
        readOnly={readOnly}
        saving={saving}
        submitLabel={isNew ? 'Add Document' : 'Save'}
        onSubmit={submit}
        onCancel={onCancel}
      />
    </Stack>
  );
}

// Who checked the details and when, while the saved check still stands; or
// what saving will do to the check.
function checkedDescription(
  nowChecked: boolean, wasChecked: boolean, recordedChanged: boolean,
  checked: { by: string | null; at: string } | null,
): string | undefined {
  if (wasChecked && !nowChecked) return 'Saving clears the check.';
  if (!nowChecked) return undefined;
  if (recordedChanged || !checked) return 'Saving records a new check by you.';
  return `Checked${checked.by ? ` by ${checked.by}` : ''} on ${formatTimestampDate(checked.at)}`;
}
