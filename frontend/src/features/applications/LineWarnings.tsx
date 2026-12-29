/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Alert, Text } from '@mantine/core';
import type { Application } from '../../api/applications';
import { claimStatusLabel } from '../claim-lines/options';
import { applicantsNotEligible } from './options';

/** Names each applicant whose claim line is not marked eligible. It warns, and never blocks. */
export default function LineWarnings({ app }: { app: Application }) {
  const applicants = applicantsNotEligible(app);
  if (applicants.length === 0) return null;
  const ineligible = applicants.some((a) => a.claim_line!.status === 'ineligible');
  return (
    <Alert color={ineligible ? 'red' : 'orange'} title="Claim line not eligible" p="xs">
      {applicants.map((a) => (
        <Text key={a.person_id} size="sm">{a.name}: {claimStatusLabel(a.claim_line!.status)}</Text>
      ))}
    </Alert>
  );
}
