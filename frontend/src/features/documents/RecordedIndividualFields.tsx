/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Divider, Group, TextInput } from '@mantine/core';
import type { BirthWindow, RecordedRole } from '../../api/documents';
import PartialDateInput from '../../components/PartialDateInput';
import { birthWindowText, type IndividualValues } from './recorded';

interface RecordedIndividualFieldsProps {
  role: RecordedRole;
  /** Who this is, such as "Father" or a person's name. */
  label: string;
  /** True for a birth certificate's subject, whose birth date is the event date. */
  hideBirthDate: boolean;
  value: IndividualValues;
  onChange: (value: IndividualValues) => void;
  /** The births the saved age implies; null when it is not known or no longer applies. */
  birthWindow: BirthWindow | null;
  errors: Record<string, string>;
}

/** What the document records about one individual. */
export default function RecordedIndividualFields({
  role, label, hideBirthDate, value, onChange, birthWindow, errors,
}: RecordedIndividualFieldsProps) {
  const error = (field: string) => errors[`recorded.${role}.${field}`];
  return (
    <>
      <Divider label={label} labelPosition="left" variant="dashed" />
      <Group grow align="flex-start">
        <TextInput
          label="Name"
          value={value.name}
          onChange={(e) => onChange({ ...value, name: e.currentTarget.value })}
          error={error('name') ?? errors[`recorded.${role}`]}
        />
        <TextInput
          label="Birth Place"
          value={value.birth_place}
          onChange={(e) => onChange({ ...value, birth_place: e.currentTarget.value })}
          error={error('birth_place')}
        />
      </Group>
      <Group align="flex-start">
        {!hideBirthDate && (
          <PartialDateInput
            label="Birth Date"
            value={value.birth_date}
            onChange={(v) => onChange({ ...value, birth_date: v })}
            error={error('birth_date')}
          />
        )}
        <TextInput
          label="Age"
          inputMode="numeric"
          maxLength={3}
          value={value.age}
          onChange={(e) => onChange({ ...value, age: e.currentTarget.value.replace(/\D/g, '') })}
          error={error('age')}
          description={birthWindow && `Born ${birthWindowText(birthWindow)}`}
          inputWrapperOrder={['label', 'input', 'description', 'error']}
        />
      </Group>
    </>
  );
}
