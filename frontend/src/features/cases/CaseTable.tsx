/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Link } from 'react-router-dom';
import { Badge, Table, Text, Button, Group } from '@mantine/core';
import type { Case, CaseSummary } from '../../api/cases';
import { progressSummary } from './progress';
import { CASE_STATUS_COLOR, caseStatusLabel } from './options';

interface CaseTableProps {
  cases: CaseSummary[];
  emptyText: string;
  /** The case being archived or unarchived. */
  archivingId?: string;
  onEdit: (c: Case) => void;
  onArchive: (c: Case) => void;
  onDelete: (c: Case) => void;
}

export default function CaseTable({ cases, emptyText, archivingId, onEdit, onArchive, onDelete }: CaseTableProps) {
  return (
    <Table striped highlightOnHover withTableBorder>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Title</Table.Th>
          <Table.Th>Status</Table.Th>
          <Table.Th>Documents</Table.Th>
          <Table.Th />
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {cases.length === 0 && (
          <Table.Tr>
            <Table.Td colSpan={4}>
              <Text c="dimmed">{emptyText}</Text>
            </Table.Td>
          </Table.Tr>
        )}
        {cases.map((c) => {
          const progress = progressSummary(c.progress);
          return (
            <Table.Tr key={c.id}>
              <Table.Td>
                <Link to={`/cases/${c.id}`}>{c.title}</Link>
              </Table.Td>
              <Table.Td>
                <Badge color={CASE_STATUS_COLOR[c.status] ?? 'gray'}>
                  {caseStatusLabel(c.status)}
                </Badge>
              </Table.Td>
              <Table.Td>
                <Text size="sm" c={progress.total === 0 ? 'dimmed' : undefined}>
                  {progress.text}
                </Text>
              </Table.Td>
              <Table.Td>
                <Group gap="xs" justify="flex-end">
                  {!c.archived_at && <Button size="xs" variant="subtle" onClick={() => onEdit(c)}>Edit</Button>}
                  <Button size="xs" variant="subtle" loading={archivingId === c.id} onClick={() => onArchive(c)}>
                    {c.archived_at ? 'Unarchive' : 'Archive'}
                  </Button>
                  {!c.archived_at && (
                    <Button size="xs" variant="subtle" color="red" onClick={() => onDelete(c)}>Delete</Button>
                  )}
                </Group>
              </Table.Td>
            </Table.Tr>
          );
        })}
      </Table.Tbody>
    </Table>
  );
}
