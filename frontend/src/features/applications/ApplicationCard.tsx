/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Button, Card, Group, Stack, Table, Text, Title } from '@mantine/core';
import type { Application } from '../../api/applications';
import type { Document } from '../../api/documents';
import type { Person } from '../../api/people';
import { formatAge } from '../../lib/dates';
import ReadinessBadge from '../documents/ReadinessBadge';
import { docTypeLabel } from '../documents/options';
import { pathNames, personName } from '../people/personName';
import ApplicationStatusPanel from './ApplicationStatusPanel';
import { applicantLabel, venueLabel } from './options';

interface ApplicationCardProps {
  app: Application;
  /** Every document in the case. */
  documents: Document[];
  people: Person[];
  readOnly: boolean;
  onEdit: () => void;
  onDelete: () => void;
  /** Signs it off, or withdraws the sign-off. */
  onSignOff: () => void;
  onOpenDocument: (doc: Document) => void;
}

export default function ApplicationCard({
  app, documents, people, readOnly, onEdit, onDelete, onSignOff, onOpenDocument,
}: ApplicationCardProps) {
  const docs = app.document_ids
    .map((id) => documents.find((d) => d.id === id))
    .filter((d): d is Document => d !== undefined);

  return (
    <Card withBorder padding="lg">
      <Stack>
        <Group justify="space-between" align="flex-start">
          <div>
            <Title order={4}>{app.name}</Title>
            <Text size="sm" c="dimmed">{venueLabel(app)}</Text>
          </div>
          <Group gap="xs">
            {!readOnly && app.status === 'ready_for_review' && <Button size="xs" onClick={onSignOff}>Sign Off</Button>}
            {!readOnly && app.status === 'ready_for_submission' && (
              <Button size="xs" variant="default" onClick={onSignOff}>Withdraw Sign-off</Button>
            )}
            <Button size="xs" variant="default" onClick={onEdit}>{readOnly ? 'View' : 'Edit'}</Button>
            {!readOnly && <Button size="xs" variant="subtle" color="red" onClick={onDelete}>Delete</Button>}
          </Group>
        </Group>

        <ApplicationStatusPanel app={app} />
        {app.notes && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{app.notes}</Text>}

        {app.applicants.length > 0 && (
          <div>
            <Text size="sm" fw={600} mb={4}>Applicants</Text>
            {app.applicants.map((a) => (
              <Text key={a.person_id} size="sm">
                {applicantLabel(a)}
                {a.claim_line && <Text span size="sm" c="dimmed"> · {pathNames(a.claim_line.path, people)}</Text>}
              </Text>
            ))}
          </div>
        )}

        {docs.length > 0 && (
          <div>
            <Text size="sm" fw={600} mb={4}>Documents</Text>
            <Table withTableBorder style={{ tableLayout: 'fixed' }}>
              <Table.Tbody>
                {docs.map((d) => (
                  <Table.Tr key={d.id} onClick={() => onOpenDocument(d)} style={{ cursor: 'pointer' }}>
                    <Table.Td style={{ width: '30%' }}><Text size="sm" truncate>{d.title}</Text></Table.Td>
                    <Table.Td><Text size="sm" truncate>{personName(d.person_id, people)}</Text></Table.Td>
                    <Table.Td><Text size="sm" c="dimmed">{docTypeLabel(d.document_type)}</Text></Table.Td>
                    <Table.Td>
                      <Text size="sm" c="dimmed">
                        {d.copy_age_days !== null && `Copy ${formatAge(d.copy_age_days)} old`}
                      </Text>
                    </Table.Td>
                    <Table.Td style={{ width: '15%' }}><ReadinessBadge doc={d} /></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </div>
        )}
      </Stack>
    </Card>
  );
}
