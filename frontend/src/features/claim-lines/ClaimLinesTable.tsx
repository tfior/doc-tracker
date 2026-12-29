/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Table, Text, Button, Group, Badge } from '@mantine/core';
import type { ClaimLine } from '../../api/claimlines';
import type { Person } from '../../api/people';
import { pathNames, personName } from '../people/personName';
import { CLAIM_STATUS_COLOR, claimStatusLabel } from './options';
import PursuedStatusAlert from './PursuedStatusAlert';

interface ClaimLinesTableProps {
  /** One applicant's claim lines. */
  lines: ClaimLine[];
  people: Person[];
  /** Whether the case has chosen a root ancestor; lines to others are dimmed. */
  rootChosen: boolean;
  onEdit: (line: ClaimLine) => void;
  /** The rest are left out when the case cannot be changed. */
  onDelete?: (line: ClaimLine) => void;
  onPursue?: (line: ClaimLine) => void;
  /** True while the case's root ancestor is being saved. */
  pursuing: boolean;
}

export default function ClaimLinesTable({
  lines, people, rootChosen, onEdit, onDelete, onPursue, pursuing,
}: ClaimLinesTableProps) {
  return (
    <Table highlightOnHover withTableBorder>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>Root Ancestor</Table.Th>
          <Table.Th>Path</Table.Th>
          <Table.Th>Status</Table.Th>
          <Table.Th>Notes</Table.Th>
          <Table.Th />
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {lines.map((line) => {
          const root = personName(line.root_person_id, people);
          const opacity = rootChosen && !line.pursued ? 0.55 : undefined;
          return (
            <Table.Tr
              key={line.id}
              onClick={() => onEdit(line)}
              bg={line.pursued ? 'var(--mantine-primary-color-light)' : undefined}
              style={{ cursor: 'pointer' }}
            >
              <Table.Td opacity={opacity}>
                <Group gap="xs">
                  <Text size="sm" fw={line.pursued ? 600 : undefined}>{root}</Text>
                  {line.pursued && <Badge variant="filled" size="sm">Pursued</Badge>}
                </Group>
              </Table.Td>
              <Table.Td opacity={opacity}>
                <Text size="sm">{pathNames(line.path, people)}</Text>
                {line.pursued && <PursuedStatusAlert status={line.status} />}
              </Table.Td>
              <Table.Td opacity={opacity}>
                <Badge color={CLAIM_STATUS_COLOR[line.status] ?? 'gray'}>
                  {claimStatusLabel(line.status)}
                </Badge>
              </Table.Td>
              <Table.Td opacity={opacity}>
                <Text size="sm" c="dimmed" lineClamp={1}>{line.notes ?? '—'}</Text>
              </Table.Td>
              <Table.Td onClick={(e) => e.stopPropagation()}>
                <Group gap="xs" justify="flex-end">
                  {onPursue && !line.pursued && (
                    <Button size="xs" variant="light" disabled={pursuing} onClick={() => onPursue(line)}>
                      Pursue {root} for this case
                    </Button>
                  )}
                  {onDelete && (
                    <Button size="xs" variant="subtle" color="red" onClick={() => onDelete(line)}>Delete</Button>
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
