/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Link } from 'react-router-dom';
import { Anchor, Card, Group, Stack, Text, Title } from '@mantine/core';
import type { Application } from '../../api/applications';
import ApplicationStatusPanel from '../applications/ApplicationStatusPanel';
import { venueLabel } from '../applications/options';

/** Each application with its own status: one can be ready while another is not. */
export default function ApplicationsSummaryCard({ caseId, applications }: { caseId: string; applications: Application[] }) {
  return (
    <Card withBorder padding="lg">
      <Group justify="space-between" mb="md">
        <Title order={4}>Applications</Title>
        <Anchor component={Link} to={`/cases/${caseId}/applications`} size="sm">View</Anchor>
      </Group>
      {applications.length === 0 && <Text size="sm" c="dimmed">No applications.</Text>}
      <Stack gap="lg">
        {applications.map((app) => (
          <div key={app.id}>
            <Text size="sm" fw={600} mb={4}>
              {app.name} <Text span size="sm" c="dimmed">{venueLabel(app)}</Text>
            </Text>
            <ApplicationStatusPanel app={app} />
          </div>
        ))}
      </Stack>
    </Card>
  );
}
