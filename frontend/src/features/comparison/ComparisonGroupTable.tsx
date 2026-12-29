/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Table, Text, Title } from '@mantine/core';
import type { ComparisonGroup } from '../../api/comparison';
import ComparisonTableRow from './ComparisonTableRow';
import IndividualText from './IndividualText';
import classes from './ComparisonGroupTable.module.css';

interface ComparisonGroupTableProps {
  caseId: string;
  group: ComparisonGroup;
  readOnly: boolean;
  onOpenDocument: (documentId: string) => void;
}

/** Everything the documents record about one person, one row for each document. */
export default function ComparisonGroupTable({ caseId, group, readOnly, onOpenDocument }: ComparisonGroupTableProps) {
  return (
    <section>
      <Title order={4}>{group.name}</Title>
      {group.relatives.map((r) => (
        <Text key={r.person_id} size="xs" component="div" className={classes.relative}>
          <Text span inherit c="dimmed">
            {r.relation === 'parent' ? 'Parent' : 'Spouse'}, from their own birth certificate:
          </Text>
          <IndividualText recorded={r.recorded} />
        </Text>
      ))}
      {group.documents.length === 0 ? <Text size="sm" c="dimmed">No documents.</Text> : (
        <Table.ScrollContainer minWidth={1000}>
          <Table withTableBorder withColumnBorders className={classes.table}>
            <Table.Thead>
              <Table.Tr>
                <Table.Th w="11%">Document</Table.Th>
                <Table.Th w="9%">Event Date</Table.Th>
                <Table.Th w="10%">Name</Table.Th>
                <Table.Th w="10%">Born / Age</Table.Th>
                <Table.Th w="9%">Birth Place</Table.Th>
                <Table.Th w="15%">Father</Table.Th>
                <Table.Th w="15%">Mother</Table.Th>
                <Table.Th w="15%">Spouse</Table.Th>
                <Table.Th w="6%" title="Details checked against scan">Checked</Table.Th>
              </Table.Tr>
            </Table.Thead>
            {group.documents.map((row) => (
              <ComparisonTableRow
                key={row.document_id}
                caseId={caseId}
                row={row}
                readOnly={readOnly}
                onOpenDocument={onOpenDocument}
              />
            ))}
          </Table>
        </Table.ScrollContainer>
      )}
    </section>
  );
}
