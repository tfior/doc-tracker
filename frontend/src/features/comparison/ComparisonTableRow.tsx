/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useEffect, useEffectEvent, useState, type FocusEvent, type KeyboardEvent } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Anchor, Button, Checkbox, Group, Table, Text } from '@mantine/core';
import type { ComparisonGroup, ComparisonRow } from '../../api/comparison';
import { updateDocument } from '../../api/documents';
import { updateLifeEvent } from '../../api/lifeevents';
import { invalidateCase } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { formatQualifiedDate, formatShortDate } from '../../lib/dates';
import { isVersionConflict } from '../../lib/errors';
import { arrowDirection, focusNeighbour } from './cellFocus';
import EditableCell, { type EditMode } from './EditableCell';
import IndividualText, { BirthText } from './IndividualText';
import { fieldText, readEdits, savedRow, typeInto, type Field, type Pending } from './rowEdits';
import classes from './ComparisonGroupTable.module.css';

interface ComparisonTableRowProps {
  caseId: string;
  /** The row as last loaded. */
  row: ComparisonRow;
  readOnly: boolean;
  onOpenDocument: (documentId: string) => void;
}

interface Column {
  label: string;
  fields: Field[];
}

/** The cell being typed in, and what to put back if that is cancelled. */
interface Editing {
  column: string;
  mode: EditMode;
  before: Pending | null;
}

/**
 * One document's row. Changes are kept here while the row is in use and saved
 * together when it is left. A save that fails leaves them in place.
 */
export default function ComparisonTableRow({ caseId, row: loaded, readOnly, onOpenDocument }: ComparisonTableRowProps) {
  const queryClient = useQueryClient();
  const [pending, setPending] = useState<Pending | null>(null);
  const [editing, setEditing] = useState<Editing | null>(null);

  const edits = readEdits(pending ?? { base: loaded, draft: {} });
  const { row, errors } = edits;
  const hasErrors = Object.keys(errors).length > 0;
  const unsaved = edits.changed || hasErrors;

  const save = useMutation({
    mutationFn: ({ base, input }: { base: ComparisonRow; input: typeof edits.input }) =>
      updateDocument(caseId, base.document_id, base.version, input),
    onSuccess: (doc) => {
      // Shown at once, so the old values do not reappear while it reloads.
      queryClient.setQueriesData<{ people: ComparisonGroup[] }>({ queryKey: ['comparison', caseId] }, (data) => data && {
        people: data.people.map((g) => ({
          ...g, documents: g.documents.map((r) => (r.document_id === doc.id ? savedRow(r, doc) : r)),
        })),
      });
      setPending(null);
      invalidateCase(queryClient, caseId);
    },
  });

  const setEvent = useMutation({
    mutationFn: ({ id, version, date }: { id: string; version: number; date: string }) =>
      updateLifeEvent(caseId, id, version, { event_date: { value: date, qualifier: 'exact' } }),
    onSuccess: () => invalidateCase(queryClient, caseId),
  });

  function saveRow() {
    // After a conflict the same save can only be refused again.
    if (!pending || save.isPending || hasErrors || isVersionConflict(save.error)) return;
    if (edits.changed) save.mutate({ base: pending.base, input: edits.input });
    else discard();
  }

  function discard() {
    setPending(null);
    save.reset();
  }

  async function reload() {
    await queryClient.refetchQueries({ queryKey: ['comparison', caseId], type: 'active' }, { throwOnError: true });
  }

  // Going back in the browser removes the row without its being left first.
  const saveOnRemoval = useEffectEvent(saveRow);
  useEffect(() => () => saveOnRemoval(), []);

  useEffect(() => {
    if (!unsaved) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [unsaved]);

  function onBlur(e: FocusEvent<HTMLElement>) {
    // Switching to another window, such as the scan, is not leaving the row.
    if (document.activeElement === e.target) return;
    const to = e.relatedTarget;
    if (!e.target.closest('td')?.contains(to)) setEditing(null);
    if (!e.currentTarget.contains(to)) saveRow();
  }

  function change(field: Field, text: string) {
    if (save.isPending) return;
    setPending((p) => typeInto(p ?? { base: loaded, draft: {} }, field, text));
  }

  function editableCell({ label, fields }: Column, content: React.ReactNode) {
    if (readOnly) return <Table.Td>{content}</Table.Td>;
    return (
      <EditableCell
        label={label}
        fields={fields}
        mode={editing?.column === label ? editing.mode : null}
        text={(f) => pending?.draft[f] ?? fieldText(row, f)}
        errors={errors}
        onOpen={(mode, text) => {
          if (save.isPending) return;
          setEditing((now) => (now?.column === label ? { ...now, mode } : { column: label, mode, before: pending }));
          if (text !== undefined) change(fields[0], text);
        }}
        onChange={change}
        onCancel={() => {
          setPending(editing?.before ?? null);
          setEditing(null);
        }}
        onClose={() => setEditing(null)}
      >
        {content}
      </EditableCell>
    );
  }

  function onCheckKeyDown(e: KeyboardEvent<HTMLElement>) {
    const direction = e.key === 'Enter' ? 'down' : arrowDirection(e.key);
    if (!direction) return;
    e.preventDefault();
    focusNeighbour(e.currentTarget.closest('td')!, direction);
  }

  // A marriage certificate gives the marriage's date as its event date.
  const hasMarriageDate = loaded.document_type !== 'marriage_certificate' || loaded.marriage_date !== null;
  const dateTyped = pending?.draft.event_date !== undefined;

  return (
    <Table.Tbody className={classes.body} onBlur={onBlur}>
      <Table.Tr data-row data-unsaved={unsaved || undefined} aria-busy={save.isPending}>
        <Table.Td>
          <Anchor
            component="button" type="button" inherit ta="left"
            // The form would be opened without the row's changes.
            disabled={unsaved}
            title={unsaved ? 'This row has changes that are not saved yet' : undefined}
            onClick={() => onOpenDocument(row.document_id)}
          >
            {row.title}
          </Anchor>
        </Table.Td>
        {editableCell({ label: 'Event date', fields: ['event_date'] }, (
          <>
            {row.event_date && formatShortDate(row.event_date)}
            {row.event_date && row.event_date_is_reference && <Reference />}
            {!dateTyped && (
              <EventNote
                row={loaded}
                readOnly={readOnly}
                saving={setEvent.isPending}
                onUse={(date, event) => setEvent.mutate({ id: event.id, version: event.version, date })}
              />
            )}
          </>
        ))}
        {editableCell({ label: 'Name', fields: ['person.name'] }, row.person.recorded?.name)}
        {editableCell({ label: 'Born / age', fields: ['person.born'] }, (
          <>
            {row.person.recorded && <BirthText recorded={row.person.recorded} />}
            {row.birth_date_is_reference && row.person.recorded?.birth_date && <Reference />}
          </>
        ))}
        {editableCell({ label: 'Birth place', fields: ['person.place'] }, row.person.recorded?.birth_place)}
        {editableCell({ label: 'Father', fields: ['father.name', 'father.born', 'father.place'] },
          row.father.recorded && <IndividualText recorded={row.father.recorded} />)}
        {editableCell({ label: 'Mother', fields: ['mother.name', 'mother.born', 'mother.place'] },
          row.mother.recorded && <IndividualText recorded={row.mother.recorded} />)}
        {editableCell({
          label: 'Spouse',
          fields: ['spouse.name', 'spouse.born', 'spouse.place', ...(hasMarriageDate ? ['marriage_date' as const] : [])],
        }, (
          <>
            {row.spouse.recorded && <IndividualText recorded={row.spouse.recorded} />}
            {row.marriage_date && <div>Married {formatShortDate(row.marriage_date)}</div>}
          </>
        ))}
        <Table.Td data-cell>
          <Checkbox
            size="xs"
            aria-label={`${row.title}: details checked against scan`}
            checked={edits.checked}
            disabled={readOnly}
            onKeyDown={onCheckKeyDown}
            onChange={(e) => {
              if (save.isPending) return;
              const checked = e.currentTarget.checked;
              setPending((p) => ({ base: p?.base ?? loaded, draft: p?.draft ?? {}, checked }));
            }}
          />
        </Table.Td>
      </Table.Tr>
      {(save.error || setEvent.error || (hasErrors && !editing)) && (
        <Table.Tr>
          <Table.Td colSpan={9}>
            {hasErrors && !editing && (
              <Group gap="xs">
                <Text size="xs" c="red">This row is not saved. Correct the cells marked in red.</Text>
                <Button size="compact-xs" variant="default" onClick={discard}>Discard changes</Button>
              </Group>
            )}
            <ErrorMessage
              error={save.error}
              title={isVersionConflict(save.error) ? 'Changed by someone else; your changes to this row are not saved' : 'This row is not saved'}
              onReload={async () => {
                await reload();
                discard();
              }}
            />
            {save.error && !isVersionConflict(save.error) && (
              <Group gap="xs" mt="xs">
                <Button size="compact-xs" onClick={saveRow}>Try again</Button>
                <Button size="compact-xs" variant="default" onClick={discard}>Discard changes</Button>
              </Group>
            )}
            <ErrorMessage
              error={setEvent.error}
              title="The event's date was not changed"
              onReload={async () => {
                await reload();
                setEvent.reset();
              }}
            />
          </Table.Td>
        </Table.Tr>
      )}
    </Table.Tbody>
  );
}

/** Marks a date the others must agree with. */
function Reference() {
  return <Text span inherit c="dimmed" fz="0.9em" title="The reference for this date"> (ref.)</Text>;
}

interface EventNoteProps {
  row: ComparisonRow;
  readOnly: boolean;
  saving: boolean;
  onUse: (date: string, event: NonNullable<ComparisonRow['life_event']>) => void;
}

// The event's own date when it differs from the one the document gives, with
// the means to correct it, or when the document's has not been filled in.
function EventNote({ row, readOnly, saving, onUse }: EventNoteProps) {
  const { life_event: event, event_date: recorded } = row;
  if (!event) return null;
  if (!recorded) {
    return event.date && (
      <Text inherit c="dimmed" fz="0.9em">Not filled in. Event says: {formatQualifiedDate(event.date)}</Text>
    );
  }
  if (!event.date_differs) return null;
  return (
    <>
      <Text inherit c="orange.8" fz="0.9em">
        {event.date ? `Event says: ${formatQualifiedDate(event.date)}` : 'Event has no date'}
      </Text>
      {!readOnly && (
        <Button
          size="compact-xs"
          variant="light"
          color="orange"
          loading={saving}
          title="Change the event's date to the one on this document"
          onClick={(e) => {
            // The button goes once the dates agree, so its cell keeps the place.
            e.currentTarget.closest('td')?.focus();
            onUse(recorded, event);
          }}
        >
          Use {formatShortDate(recorded)}
        </Button>
      )}
    </>
  );
}
