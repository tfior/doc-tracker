/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { Radio, Stack, Select, Textarea, Text } from '@mantine/core';
import type { Person } from '../../api/people';
import ErrorMessage from '../../components/ErrorMessage';
import FormButtons from '../../components/FormButtons';
import FormFields from '../../components/FormFields';
import type { ClaimLineFormValues } from './claimLineFormValues';
import { fieldErrors } from '../../lib/errors';
import { pathNames, personName, personOptions } from '../people/personName';
import { CLAIM_STATUS_OPTIONS } from './options';

const SHOWN_FIELDS = ['applicant_person_id', 'root_person_id', 'path', 'status', 'notes'];

interface ClaimLineFormProps {
  initial: ClaimLineFormValues;
  isNew: boolean;
  /** Shows the record without letting it be changed. */
  readOnly: boolean;
  people: Person[];
  /** The paths to choose from, when there is more than one. */
  paths: string[][];
  /** Called when the applicant or root ancestor changes, so the paths no longer apply. */
  onPairChange: () => void;
  saving: boolean;
  error: unknown;
  onSubmit: (values: ClaimLineFormValues) => void;
  onCancel: () => void;
  onReload: () => Promise<void>;
}

export default function ClaimLineForm({ initial, isNew, readOnly, people, paths, onPairChange, saving, error, onSubmit, onCancel, onReload }: ClaimLineFormProps) {
  const [values, setValues] = useState(initial);
  const [pathMissing, setPathMissing] = useState(false);
  const errors = fieldErrors(error);

  function setPair(pair: Partial<ClaimLineFormValues>) {
    setValues({ ...values, ...pair, path: null });
    setPathMissing(false);
    onPairChange();
  }

  function submit() {
    const missing = paths.length > 0 && !values.path;
    setPathMissing(missing);
    if (!missing) onSubmit(values);
  }

  return (
    <Stack>
      <FormFields readOnly={readOnly}>
        {isNew ? (
          <>
            <Select
              label="Applicant"
              description="The person claiming citizenship"
              data={personOptions(people)}
              value={values.applicant_person_id || null}
              onChange={(v) => setPair({ applicant_person_id: v ?? '' })}
              error={errors.applicant_person_id}
              searchable
              required
            />
            <Select
              label="Root Ancestor"
              description="The ancestor the applicant claims through"
              data={personOptions(people)}
              value={values.root_person_id || null}
              onChange={(v) => setPair({ root_person_id: v ?? '' })}
              error={errors.root_person_id}
              searchable
              required
            />
            {paths.length > 0 && (
              <Radio.Group
                label="Path"
                description="More than one path leads from the root ancestor to the applicant. Choose which one this claim line follows."
                value={values.path?.join() ?? ''}
                onChange={(v) => setValues({ ...values, path: paths.find((p) => p.join() === v) ?? null })}
                error={errors.path ?? (pathMissing && !values.path && 'Choose a path.')}
                required
              >
                <Stack gap="xs" mt="xs">
                  {paths.map((p) => <Radio key={p.join()} value={p.join()} label={pathNames(p, people)} />)}
                </Stack>
              </Radio.Group>
            )}
          </>
        ) : (
          <div>
            <Text size="sm" c="dimmed">
              Applicant: <strong>{personName(values.applicant_person_id, people)}</strong>
            </Text>
            <Text size="sm" c="dimmed">
              Root ancestor: <strong>{personName(values.root_person_id, people)}</strong>
            </Text>
            <Text size="sm" c="dimmed">Path: {pathNames(values.path ?? [], people)}</Text>
          </div>
        )}
        <Select
          label="Status"
          data={CLAIM_STATUS_OPTIONS}
          value={values.status}
          onChange={(v) => setValues({ ...values, status: v ?? 'not_yet_researched' })}
          error={errors.status}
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
      <ErrorMessage error={error} shownFields={SHOWN_FIELDS} onReload={onReload} />
      <FormButtons
        readOnly={readOnly}
        saving={saving}
        submitLabel={isNew ? 'Add' : 'Save'}
        onSubmit={submit}
        onCancel={onCancel}
      />
    </Stack>
  );
}
