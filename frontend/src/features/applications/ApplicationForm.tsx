/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { MultiSelect, Select, Stack, Textarea, TextInput } from '@mantine/core';
import ErrorMessage from '../../components/ErrorMessage';
import FormButtons from '../../components/FormButtons';
import FormFields from '../../components/FormFields';
import { fieldErrors } from '../../lib/errors';
import type { ApplicationFormValues } from './applicationFormValues';
import { VENUE_TYPE_OPTIONS } from './options';

interface ApplicationFormProps {
  initial: ApplicationFormValues;
  isNew: boolean;
  /** Shows the record without letting it be changed. */
  readOnly: boolean;
  /** The people who can be applicants, including any already chosen. */
  applicantOptions: { value: string; label: string }[];
  saving: boolean;
  error: unknown;
  onSubmit: (values: ApplicationFormValues) => void;
  onCancel: () => void;
  onReload: () => Promise<void>;
}

export default function ApplicationForm({
  initial, isNew, readOnly, applicantOptions, saving, error, onSubmit, onCancel, onReload,
}: ApplicationFormProps) {
  const [values, setValues] = useState(initial);
  const errors = fieldErrors(error);

  return (
    <Stack>
      <FormFields readOnly={readOnly}>
        <TextInput
          label="Name"
          placeholder="For example, Chicago consulate"
          value={values.name}
          onChange={(e) => setValues({ ...values, name: e.currentTarget.value })}
          error={errors.name}
          required
          data-autofocus
        />
        <Select
          label="Venue Type"
          data={VENUE_TYPE_OPTIONS}
          value={values.venue_type || null}
          onChange={(v) => setValues({ ...values, venue_type: v ?? '' })}
          error={errors.venue_type}
          required
        />
        <TextInput
          label="Venue"
          placeholder="Which consulate, comune or court"
          value={values.venue}
          onChange={(e) => setValues({ ...values, venue: e.currentTarget.value })}
          error={errors.venue}
        />
        <MultiSelect
          label="Applicants"
          description="Each applies through their claim line to the root ancestor the case is pursuing"
          data={applicantOptions}
          value={values.applicant_person_ids}
          onChange={(v) => setValues({ ...values, applicant_person_ids: v })}
          error={errors.applicant_person_ids}
          searchable
        />
        <Textarea
          label="Notes"
          value={values.notes}
          onChange={(e) => setValues({ ...values, notes: e.currentTarget.value })}
          error={errors.notes}
          autosize
          minRows={2}
        />
      </FormFields>
      <ErrorMessage
        error={error}
        shownFields={['name', 'venue_type', 'venue', 'applicant_person_ids', 'notes']}
        onReload={onReload}
      />
      <FormButtons
        readOnly={readOnly}
        saving={saving}
        submitLabel={isNew ? 'Add Application' : 'Save'}
        onSubmit={() => onSubmit(values)}
        onCancel={onCancel}
      />
    </Stack>
  );
}
