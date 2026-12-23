/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { Stack, TextInput, Select, Checkbox } from '@mantine/core';
import type { Person } from '../../api/people';
import QualifiedDateInput from '../../components/QualifiedDateInput';
import ErrorMessage from '../../components/ErrorMessage';
import FormButtons from '../../components/FormButtons';
import FormFields from '../../components/FormFields';
import type { LifeEventFormValues } from './lifeEventFormValues';
import { fieldErrors } from '../../lib/errors';
import { personOptions } from '../people/personName';
import { EVENT_TYPE_OPTIONS } from './options';

const SHOWN_FIELDS = [
  'person_id', 'event_type', 'event_date', 'event_place',
  'spouse_person_id', 'spouse_name', 'spouse_birth_date', 'spouse_birth_place',
  'divorce_date', 'divorce_place', 'notes',
];

interface LifeEventFormProps {
  initial: LifeEventFormValues;
  isNew: boolean;
  /** Shows the record without letting it be changed. */
  readOnly: boolean;
  people: Person[];
  /** Hides the person field; the event stays with its person. */
  hidePerson: boolean;
  saving: boolean;
  error: unknown;
  onSubmit: (values: LifeEventFormValues) => void;
  onCancel: () => void;
  onReload: () => Promise<void>;
}

export default function LifeEventForm({
  initial, isNew, readOnly, people, hidePerson, saving, error, onSubmit, onCancel, onReload,
}: LifeEventFormProps) {
  const [values, setValues] = useState(initial);
  const errors = fieldErrors(error);

  function set<K extends keyof LifeEventFormValues>(key: K, value: LifeEventFormValues[K]) {
    setValues((prev) => ({ ...prev, [key]: value }));
  }

  return (
    <Stack>
      <FormFields readOnly={readOnly}>
        {!hidePerson && (
          <Select
            label="Person"
            description={isNew ? undefined : "Changing the person moves this event's documents with it."}
            data={personOptions(people)}
            value={values.person_id}
            onChange={(v) => set('person_id', v ?? '')}
            error={errors.person_id}
            searchable
            required
          />
        )}
        <Select
          label="Event Type"
          data={EVENT_TYPE_OPTIONS}
          value={values.event_type}
          onChange={(v) => set('event_type', v ?? '')}
          error={errors.event_type}
          required
        />
        <QualifiedDateInput
          label="Date"
          field="event_date"
          value={values.event_date}
          onChange={(v) => set('event_date', v)}
          errors={errors}
        />
        <TextInput
          label="Place"
          value={values.event_place}
          onChange={(e) => set('event_place', e.currentTarget.value)}
          error={errors.event_place}
        />
        {values.event_type === 'marriage' && (
          <>
            <Select
              label="Spouse"
              description="Choose the spouse if they are a person in this case. Otherwise, enter their details below."
              placeholder="Not a person in this case"
              data={personOptions(people.filter((p) => p.id !== values.person_id))}
              value={values.spouse_person_id || null}
              onChange={(v) => set('spouse_person_id', v ?? '')}
              error={errors.spouse_person_id}
              searchable
              clearable
            />
            {!values.spouse_person_id && (
              <>
                <TextInput
                  label="Spouse Name"
                  value={values.spouse_name}
                  onChange={(e) => set('spouse_name', e.currentTarget.value)}
                  error={errors.spouse_name}
                />
                <QualifiedDateInput
                  label="Spouse Birth Date"
                  field="spouse_birth_date"
                  value={values.spouse_birth_date}
                  onChange={(v) => set('spouse_birth_date', v)}
                  errors={errors}
                />
                <TextInput
                  label="Spouse Birth Place"
                  value={values.spouse_birth_place}
                  onChange={(e) => set('spouse_birth_place', e.currentTarget.value)}
                  error={errors.spouse_birth_place}
                />
              </>
            )}
            <Checkbox
              label="Marriage ended in divorce"
              checked={values.divorced}
              onChange={(e) => set('divorced', e.currentTarget.checked)}
            />
            {values.divorced && (
              <>
                <QualifiedDateInput
                  label="Divorce Date"
                  field="divorce_date"
                  value={values.divorce_date}
                  onChange={(v) => set('divorce_date', v)}
                  errors={errors}
                />
                <TextInput
                  label="Divorce Place"
                  description="Where the divorce was granted."
                  value={values.divorce_place}
                  onChange={(e) => set('divorce_place', e.currentTarget.value)}
                  error={errors.divorce_place}
                />
              </>
            )}
          </>
        )}
        <TextInput
          label="Notes"
          value={values.notes}
          onChange={(e) => set('notes', e.currentTarget.value)}
          error={errors.notes}
        />
      </FormFields>
      <ErrorMessage
        error={error}
        shownFields={SHOWN_FIELDS.filter((f) => !(hidePerson && f === 'person_id'))}
        onReload={onReload}
      />
      <FormButtons
        readOnly={readOnly}
        saving={saving}
        submitLabel={isNew ? 'Add Event' : 'Save'}
        onSubmit={() => onSubmit(values)}
        onCancel={onCancel}
      />
    </Stack>
  );
}
