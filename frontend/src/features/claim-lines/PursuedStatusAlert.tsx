/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Alert, Text } from '@mantine/core';
import { claimStatusLabel } from './options';

/**
 * Warns when a claim line the case pursues is not eligible. It never stops
 * anything: eligibility can change as research or the law does.
 */
export default function PursuedStatusAlert({ status }: { status: string }) {
  if (status === 'eligible') return null;
  if (status === 'ineligible') {
    return (
      <Alert color="red" title="Pursued, but ineligible" mt="xs">
        The case is pursuing this claim line, but it is marked ineligible.
      </Alert>
    );
  }
  return (
    <Text size="sm" c="orange" mt={4}>
      Pursued, but not confirmed eligible: {claimStatusLabel(status)}.
    </Text>
  );
}
