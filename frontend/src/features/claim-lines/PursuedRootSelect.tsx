/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Select } from '@mantine/core';
import type { ClaimLine } from '../../api/claimlines';
import type { Person } from '../../api/people';
import { personOptions } from '../people/personName';

interface PursuedRootSelectProps {
  lines: ClaimLine[];
  people: Person[];
  value: string | null;
  readOnly: boolean;
  saving: boolean;
  onChange: (rootId: string | null) => void;
}

/** Chooses the case's root ancestor, from those its claim lines lead to. */
export default function PursuedRootSelect({ lines, people, value, readOnly, saving, onChange }: PursuedRootSelectProps) {
  const roots = new Set(lines.map((l) => l.root_person_id));
  return (
    <Select
      label="Root ancestor for this case"
      description="Each applicant's claim line to this ancestor is the one being pursued. It can be changed at any time."
      placeholder={roots.size === 0 ? 'Add a claim line first' : 'None chosen'}
      data={personOptions(people.filter((p) => roots.has(p.id)))}
      value={value}
      onChange={onChange}
      disabled={readOnly || saving || roots.size === 0}
      clearable
      searchable
      maw={480}
      mb="lg"
    />
  );
}
