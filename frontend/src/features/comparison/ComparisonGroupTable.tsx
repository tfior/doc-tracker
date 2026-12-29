/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Anchor, Table, Text, Title } from '@mantine/core';
import type { ComparisonGroup, ComparisonRow } from '../../api/comparison';
import { formatQualifiedDate, formatShortDate } from '../../lib/dates';
import IndividualText, { BirthText } from './IndividualText';
import classes from './ComparisonGroupTable.module.css';

interface ComparisonGroupTableProps {
  group: ComparisonGroup;
  onOpenDocument: (documentId: string) => void;
}

/** Everything the documents record about one person, one row for each document. */
export default function ComparisonGroupTable({ group, onOpenDocument }: ComparisonGroupTableProps) {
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
                <Table.Th w="12%">Document</Table.Th>
                <Table.Th w="9%">Event Date</Table.Th>
                <Table.Th w="11%">Name</Table.Th>
                <Table.Th w="11%">Born / Age</Table.Th>
                <Table.Th w="9%">Birth Place</Table.Th>
                <Table.Th w="16%">Father</Table.Th>
                <Table.Th w="16%">Mother</Table.Th>
                <Table.Th w="16%">Spouse</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {group.documents.map((row) => (
                <Table.Tr key={row.document_id}>
                  <Table.Td>
                    <Anchor component="button" type="button" inherit ta="left" onClick={() => onOpenDocument(row.document_id)}>
                      {row.title}
                    </Anchor>
                  </Table.Td>
                  <Table.Td><EventDate row={row} /></Table.Td>
                  <Table.Td>{row.person.recorded?.name}</Table.Td>
                  <Table.Td>
                    {row.person.recorded && <BirthText recorded={row.person.recorded} />}
                    {row.birth_date_is_reference && row.person.recorded?.birth_date && <Reference />}
                  </Table.Td>
                  <Table.Td>{row.person.recorded?.birth_place}</Table.Td>
                  <Table.Td>{row.father.recorded && <IndividualText recorded={row.father.recorded} />}</Table.Td>
                  <Table.Td>{row.mother.recorded && <IndividualText recorded={row.mother.recorded} />}</Table.Td>
                  <Table.Td>
                    {row.spouse.recorded && <IndividualText recorded={row.spouse.recorded} />}
                    {row.marriage_date && <div>Married {formatShortDate(row.marriage_date)}</div>}
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </section>
  );
}

/** Marks a date the others must agree with. */
function Reference() {
  return <Text span inherit c="dimmed" fz="0.9em" title="The reference for this date"> (ref.)</Text>;
}

// The date the document gives, with the event's own date when the two differ
// or the document's has not been filled in.
function EventDate({ row }: { row: ComparisonRow }) {
  const event = row.life_event;
  return (
    <>
      {row.event_date && formatShortDate(row.event_date)}
      {row.event_date && row.event_date_is_reference && <Reference />}
      {event?.date_differs && (
        <Text inherit c="orange.8" fz="0.9em">
          {event.date ? `Event says: ${formatQualifiedDate(event.date)}` : 'Event has no date'}
        </Text>
      )}
      {!row.event_date && event?.date && (
        <Text inherit c="dimmed" fz="0.9em">Not filled in. Event says: {formatQualifiedDate(event.date)}</Text>
      )}
    </>
  );
}
