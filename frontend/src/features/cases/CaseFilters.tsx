/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Group, SegmentedControl, Select, TextInput } from '@mantine/core';
import type { CaseFilter } from '../../api/cases';
import { CASE_STATUS_OPTIONS } from './options';

interface CaseFiltersProps {
  filter: CaseFilter;
  onChange: (filter: CaseFilter) => void;
}

export default function CaseFilters({ filter, onChange }: CaseFiltersProps) {
  return (
    <Group mb="md">
      <TextInput
        aria-label="Search by title"
        placeholder="Search by title"
        value={filter.q}
        onChange={(e) => onChange({ ...filter, q: e.currentTarget.value })}
      />
      <Select
        aria-label="Status"
        placeholder="Any status"
        data={CASE_STATUS_OPTIONS}
        value={filter.status || null}
        onChange={(v) => onChange({ ...filter, status: v ?? '' })}
        clearable
      />
      <SegmentedControl
        aria-label="Current or archived cases"
        data={[{ value: 'current', label: 'Current' }, { value: 'archived', label: 'Archived' }]}
        value={filter.archived ? 'archived' : 'current'}
        onChange={(v) => onChange({ ...filter, archived: v === 'archived' })}
      />
    </Group>
  );
}
