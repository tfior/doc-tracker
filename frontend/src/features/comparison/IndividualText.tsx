/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Text } from '@mantine/core';
import type { Individual } from '../../api/documents';
import { formatShortDate } from '../../lib/dates';
import { joinParts } from './text';

/** A birth date, or an age with the births it allows, quieter than the age itself. */
export function BirthText({ recorded }: { recorded: Individual }) {
  const { birth_date, age, birth_window } = recorded;
  return (
    <>
      {birth_date && formatShortDate(birth_date)}
      {birth_date && age !== null && ', '}
      {age}
      {birth_window && (
        <Text span inherit c="dimmed" fz="0.9em">
          {' '}({formatShortDate(birth_window.earliest)} – {formatShortDate(birth_window.latest)})
        </Text>
      )}
    </>
  );
}

/** A parent or spouse in one cell: the name, then the birth details and place. */
export default function IndividualText({ recorded }: { recorded: Individual }) {
  const { name, birth_date, age, birth_place } = recorded;
  return (
    <>
      {name && <div>{name}</div>}
      {(birth_date || age !== null || birth_place) && (
        <div>
          {joinParts([
            (birth_date || age !== null) && <BirthText key="born" recorded={recorded} />,
            birth_place,
          ])}
        </div>
      )}
    </>
  );
}
