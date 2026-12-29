/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Badge, Group, List, Stack, Text } from '@mantine/core';
import type { Application, SignOff } from '../../api/applications';
import { formatTimestampDate } from '../../lib/dates';
import LineWarnings from './LineWarnings';
import { APPLICATION_STATUS_COLOR, APPLICATION_STATUS_LABELS, applicantLabel, endReasonLabel } from './options';

/**
 * An application's status with everything that qualifies it: what is missing,
 * claim lines that are not eligible, and who signed it off and what they
 * noted. Used wherever the status is shown, so no one sees it without these.
 */
export default function ApplicationStatusPanel({ app }: { app: Application }) {
  const withoutLine = app.applicants.filter((a) => !a.claim_line);
  return (
    <Stack gap="xs">
      <Group gap="xs">
        <Badge color={APPLICATION_STATUS_COLOR[app.status]}>{APPLICATION_STATUS_LABELS[app.status]}</Badge>
        <Text size="sm" c="dimmed">
          {app.documents_total === 0 ? 'No documents yet' : `${app.documents_ready} of ${app.documents_total} documents ready`}
        </Text>
      </Group>
      {app.applicants.length === 0 && <Text size="sm" c="orange">No applicants yet.</Text>}
      {withoutLine.map((a) => (
        <Text key={a.person_id} size="sm" c="orange">
          {applicantLabel(a)} has no claim line to the root ancestor the case is pursuing.
        </Text>
      ))}
      <LineWarnings app={app} />
      {app.sign_off && <SignOffText signOff={app.sign_off} />}
    </Stack>
  );
}

function SignOffText({ signOff }: { signOff: SignOff }) {
  const signed = `${signOff.signed_off_by.name} on ${formatTimestampDate(signOff.signed_off_at)}`;
  const note = signOff.note && (
    <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>Note: {signOff.note}</Text>
  );
  if (!signOff.ended_at) {
    return <div><Text size="sm">Signed off by {signed}.</Text>{note}</div>;
  }

  const endedBy = `${signOff.ended_by?.name ?? 'Someone'} on ${formatTimestampDate(signOff.ended_at)}`;
  if (signOff.end_reasons.some((r) => r.code === 'withdrawn')) {
    return <Text size="sm" c="dimmed">The sign-off by {signed} was withdrawn by {endedBy}.</Text>;
  }
  return (
    <div>
      <Text size="sm" c="orange">The sign-off by {signed} ended with a change by {endedBy}:</Text>
      <List size="sm">
        {signOff.end_reasons.map((r, i) => <List.Item key={i}>{endReasonLabel(r)}</List.Item>)}
      </List>
    </div>
  );
}
