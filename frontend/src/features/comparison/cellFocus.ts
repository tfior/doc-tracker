/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

export type Direction = 'up' | 'down' | 'left' | 'right';

const ARROWS: Record<string, Direction> = {
  ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right',
};

/** The direction of an arrow key, or undefined for any other key. */
export function arrowDirection(key: string): Direction | undefined {
  return ARROWS[key];
}

/**
 * Moves to the next cell in a direction, and reports whether there was one. Up
 * and down continue from one person's table into the next.
 */
export function focusNeighbour(cell: HTMLElement, direction: Direction): boolean {
  const row = cell.closest<HTMLElement>('tr[data-row]');
  if (!row) return false;
  const column = cellsOf(row).indexOf(cell);

  let next: HTMLElement | undefined;
  if (direction === 'left' || direction === 'right') {
    next = cellsOf(row)[column + (direction === 'left' ? -1 : 1)];
  } else {
    const rows = [...document.querySelectorAll<HTMLElement>('tr[data-row]')];
    const nextRow = rows[rows.indexOf(row) + (direction === 'up' ? -1 : 1)];
    next = nextRow && cellsOf(nextRow)[column];
  }
  if (!next) return false;
  // The tick is a control of its own, so it takes the focus instead of its cell.
  (next.querySelector<HTMLElement>('input[type="checkbox"]') ?? next).focus();
  return true;
}

function cellsOf(row: HTMLElement): HTMLElement[] {
  return [...row.querySelectorAll<HTMLElement>('td[data-cell]')];
}
