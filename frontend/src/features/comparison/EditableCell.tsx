/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { ClipboardEvent, KeyboardEvent, MouseEvent, ReactNode } from 'react';
import { flushSync } from 'react-dom';
import { Table, Text } from '@mantine/core';
import { arrowDirection, focusNeighbour } from './cellFocus';
import { FIELD_LABELS, type Field } from './rowEdits';
import classes from './ComparisonGroupTable.module.css';

/** Typing over a cell replaces its text, and the arrow keys then leave it;
 * editing keeps the text, and they move within it. */
export type EditMode = 'replace' | 'edit';

interface EditableCellProps {
  label: string;
  /** One value, or several that open together, such as a parent's. */
  fields: Field[];
  /** Null when the cell is only selected, or not in use. */
  mode: EditMode | null;
  text: (field: Field) => string;
  errors: Partial<Record<Field, string>>;
  /** Opens the cell, or changes how an open one is edited. With text, that
   * replaces the first value. */
  onOpen: (mode: EditMode, text?: string) => void;
  onChange: (field: Field, text: string) => void;
  /** Puts back what the cell held when it was opened, and closes it. */
  onCancel: () => void;
  onClose: () => void;
  /** How the cell looks when it is not open. */
  children: ReactNode;
}

/** A table cell that is typed into in place, as in a spreadsheet. */
export default function EditableCell(props: EditableCellProps) {
  const { label, fields, mode, text, errors, onOpen, onChange, onCancel, onClose, children } = props;

  function open(cell: HTMLElement, how: EditMode, replacement?: string) {
    // The input must exist before the key's own default action, which then
    // types into it. That way accented letters work too.
    flushSync(() => onOpen(how, replacement));
    const input = cell.querySelector('input');
    input?.focus();
    input?.setSelectionRange(input.value.length, input.value.length);
  }

  function onCellKeyDown(e: KeyboardEvent<HTMLElement>) {
    // Keys pressed in the cell's inputs or buttons are theirs.
    if (e.target !== e.currentTarget) return;
    const cell = e.currentTarget;
    const accent = e.key === 'Dead';
    if ((e.ctrlKey || e.metaKey || e.altKey) && !accent && !e.getModifierState('AltGraph')) return;

    const direction = arrowDirection(e.key);
    if (direction) {
      e.preventDefault();
      focusNeighbour(cell, direction);
    } else if (e.key === 'Enter' || e.key === 'F2') {
      e.preventDefault();
      open(cell, 'edit');
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault();
      // A cell of several values is opened to clear one, never emptied at once.
      if (fields.length === 1) onChange(fields[0], '');
    } else if (e.key === ' ') {
      e.preventDefault();
    } else if (e.key.length === 1 || accent) {
      open(cell, 'replace', '');
    }
  }

  function onPaste(e: ClipboardEvent<HTMLElement>) {
    if (e.target !== e.currentTarget) return;
    e.preventDefault();
    const pasted = e.clipboardData.getData('text/plain').replace(/\s+/g, ' ').trim();
    if (pasted) open(e.currentTarget, 'edit', pasted);
  }

  function onInputKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.nativeEvent.isComposing) return;
    const cell = e.currentTarget.closest('td')!;
    const direction = arrowDirection(e.key);
    if (e.key === 'Escape') {
      e.preventDefault();
      cell.focus();
      onCancel();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (!focusNeighbour(cell, 'down')) {
        cell.focus();
        onClose();
      }
    } else if (direction && mode === 'replace' && fields.length === 1) {
      e.preventDefault();
      if (!focusNeighbour(cell, direction)) {
        cell.focus();
        onClose();
      }
    }
  }

  function onMouseDown(e: MouseEvent<HTMLElement>) {
    // Clicking beside an open cell's inputs must not take the focus from them.
    if (mode && e.target === e.currentTarget) e.preventDefault();
  }

  function onDoubleClick(e: MouseEvent<HTMLElement>) {
    if (!mode && !(e.target as HTMLElement).closest('button')) open(e.currentTarget, 'edit');
  }

  const failed = fields.filter((f) => errors[f]);
  return (
    <Table.Td
      data-cell
      // While open, the cell's inputs are the stops for Tab.
      tabIndex={mode ? -1 : 0}
      className={classes.cell}
      data-invalid={(!mode && failed.length > 0) || undefined}
      onKeyDown={onCellKeyDown}
      onPaste={onPaste}
      onMouseDown={onMouseDown}
      onDoubleClick={onDoubleClick}
    >
      {mode && fields.map((f) => (
        <input
          key={f}
          className={classes.input}
          value={text(f)}
          onChange={(e) => onChange(f, e.currentTarget.value)}
          onKeyDown={onInputKeyDown}
          onMouseDown={() => { if (mode === 'replace') onOpen('edit'); }}
          placeholder={fields.length > 1 ? FIELD_LABELS[f] : undefined}
          aria-label={fields.length > 1 ? `${label}: ${FIELD_LABELS[f]}` : label}
          autoComplete="off"
          spellCheck={false}
        />
      ))}
      {!mode && failed.length === 0 && children}
      {!mode && failed.length > 0 && (
        <>
          {fields.map((f) => text(f) && <div key={f}>{text(f)}</div>)}
          {failed.map((f) => <Text key={f} inherit c="red" fz="0.9em">{errors[f]}</Text>)}
        </>
      )}
    </Table.Td>
  );
}
