/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { DateQualifier, QualifiedDate } from '../api/dates';

// Mirrors of the server's date checks, for feedback while typing, and the
// formatting of dates for display. The server has the final say on what is
// valid (architecture.md, Division of Responsibility).

export const MONTHS = [
  'January', 'February', 'March', 'April', 'May', 'June',
  'July', 'August', 'September', 'October', 'November', 'December',
];

/** The number of days in a month. February has 29 when the year is not yet known. */
export function daysInMonth(year: number | null, month: number): number {
  if (month === 2 && year === null) return 29;
  // setUTCFullYear, unlike Date.UTC, does not read years below 100 as 19xx.
  const d = new Date(0);
  d.setUTCFullYear(year ?? 2000, month, 0);
  return d.getUTCDate();
}

/** A partial date as the three fields of the date input. Blank means not known. */
export interface DateParts {
  year: string;
  month: string; // "1" to "12"
  day: string;
}

export const NO_DATE: DateParts = { year: '', month: '', day: '' };

export function isFourDigitYear(year: string): boolean {
  return /^\d{4}$/.test(year) && year !== '0000';
}

export function dateParts(value: string | null | undefined): DateParts {
  if (!value) return NO_DATE;
  const [year = '', month = '', day = ''] = value.split('-');
  return { year, month: month ? String(Number(month)) : '', day: day ? String(Number(day)) : '' };
}

/** The partial date the parts make, or null when every part is blank. Only the
 * parts that are known are included, so 1890 and March stays "1890-03". A
 * month or day with no year is still sent, so the server refuses it with a
 * message instead of the date being cleared. */
export function partialDate(parts: DateParts): string | null {
  const year = parts.year.trim();
  if (year === '' && !parts.month && !parts.day) return null;
  if (!parts.month) return year;
  const month = parts.month.padStart(2, '0');
  if (!parts.day) return `${year}-${month}`;
  return `${year}-${month}-${parts.day.padStart(2, '0')}`;
}

/** Writes a partial date in words, day first: "4 March 1890", "March 1890", "1890". */
export function formatPartialDate(value: string): string {
  const { year, month, day } = dateParts(value);
  if (!month) return year;
  const monthName = MONTHS[Number(month) - 1];
  return day ? `${day} ${monthName} ${year}` : `${monthName} ${year}`;
}

/** The same with a short month, for tables: "4 Mar 1890", "Mar 1890", "1890". */
export function formatShortDate(value: string): string {
  const { year, month, day } = dateParts(value);
  if (!month) return year;
  const monthName = MONTHS[Number(month) - 1].slice(0, 3);
  return day ? `${day} ${monthName} ${year}` : `${monthName} ${year}`;
}

/**
 * Reads a date typed as text: "4 Mar 1921", "March 4, 1921", "Mar 1921",
 * "1921" or "1921-03-04". Returns the partial date, or why it was refused. A
 * date typed only in numbers is refused, because 4/3/1921 is April to some and
 * March to others.
 */
export function parseTypedDate(text: string): { value: string } | { error: string } {
  const typed = text.trim().toLowerCase().replace(/([a-z])\./g, '$1').replace(/\s+/g, ' ');
  const iso = /^(\d{4})(?:-(\d{1,2})(?:-(\d{1,2}))?)?$/.exec(typed);
  const dayFirst = /^(?:(\d{1,2})[ -]?)?([a-z]{3,})[ -]?(\d{4})$/.exec(typed);
  const monthFirst = /^([a-z]{3,}) (\d{1,2})(?:, ?| )(\d{4})$/.exec(typed);

  let year: string, month: number | null, day: string | undefined;
  if (iso) {
    [year, month, day] = [iso[1], iso[2] ? Number(iso[2]) : null, iso[3]];
  } else if (dayFirst) {
    [year, month, day] = [dayFirst[3], monthNumber(dayFirst[2]), dayFirst[1]];
  } else if (monthFirst) {
    [year, month, day] = [monthFirst[3], monthNumber(monthFirst[1]), monthFirst[2]];
  } else if (/^\d{1,4}[/.-]\d{1,2}[/.-]\d{1,4}$/.test(typed)) {
    return { error: 'Type the month as a word, such as 4 Mar 1921. In numbers, the day and month can be mistaken for each other.' };
  } else {
    return { error: 'Type a date such as 4 Mar 1921, Mar 1921 or 1921.' };
  }

  if (!isFourDigitYear(year)) return { error: 'Type the year with four digits.' };
  if (month !== null && (month < 1 || month > 12)) return { error: 'There is no such month.' };
  if (month !== null && day && (Number(day) < 1 || Number(day) > daysInMonth(Number(year), month))) {
    return { error: 'There is no such day in that month.' };
  }
  return { value: partialDate({ year, month: month === null ? '' : String(month), day: day ?? '' })! };
}

/** The month a word of three letters or more begins the name of, or 0. */
function monthNumber(word: string): number {
  return MONTHS.findIndex((m) => m.toLowerCase().startsWith(word)) + 1;
}

export const QUALIFIER_OPTIONS: { value: DateQualifier; label: string }[] = [
  { value: 'exact', label: 'Exactly' },
  { value: 'about', label: 'About' },
  { value: 'before', label: 'Before' },
  { value: 'after', label: 'After' },
  { value: 'between', label: 'Between' },
];

/** Writes a qualified date in words: "4 March 1890", "about 1890", "between 1890 and 1892". */
export function formatQualifiedDate(date: QualifiedDate): string {
  const value = formatPartialDate(date.value);
  switch (date.qualifier) {
    case 'exact': return value;
    case 'between': return `between ${value} and ${date.end ? formatPartialDate(date.end) : '?'}`;
    default: return `${date.qualifier} ${value}`;
  }
}

/** A qualified date as the fields of the qualified date input. */
export interface QualifiedDateParts {
  qualifier: DateQualifier;
  start: DateParts;
  end: DateParts;
}

export function qualifiedDateParts(date: QualifiedDate | null | undefined): QualifiedDateParts {
  return {
    qualifier: date?.qualifier ?? 'exact',
    start: dateParts(date?.value),
    end: dateParts(date?.end),
  };
}

/** The qualified date the parts make, or null when the start is blank. An end
 * is sent only for a range, and only when some part of it is given; the server
 * reports one that is missing. */
export function qualifiedDate(parts: QualifiedDateParts): QualifiedDate | null {
  const value = partialDate(parts.start);
  if (value === null) return null;
  const end = parts.qualifier === 'between' ? partialDate(parts.end) : null;
  return end === null ? { value, qualifier: parts.qualifier } : { value, qualifier: parts.qualifier, end };
}

/** A moment's day in the user's time zone, as YYYY-MM-DD for a date input. */
export function localDay(moment: string | Date): string {
  const d = new Date(moment);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/** The start of a YYYY-MM-DD day in the user's time zone, as a timestamp to send. */
export function startOfLocalDay(day: string): string {
  const [y, m, d] = day.split('-').map(Number);
  return new Date(y, m - 1, d).toISOString();
}

/** A timestamp shown as a date in the user's time zone, for example "5 Nov 2026". */
export function formatTimestampDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
}

/** A number of days, for example "1 day" or "12 days". */
export function formatDays(days: number): string {
  return days === 1 ? '1 day' : `${days} days`;
}

/**
 * An age in days, roughly: days under a month, then months, then years and
 * months, for example "3 weeks", "about 4 months", "about 1 year 2 months".
 */
export function formatAge(days: number): string {
  if (days < 14) return formatDays(days);
  if (days < 30) return `${Math.floor(days / 7)} weeks`;
  const months = Math.max(1, Math.floor(days / 30.44));
  if (months < 12) return `about ${months === 1 ? '1 month' : `${months} months`}`;
  const years = Math.floor(months / 12);
  const rest = months % 12;
  const y = years === 1 ? '1 year' : `${years} years`;
  return `about ${y}${rest ? ` ${rest === 1 ? '1 month' : `${rest} months`}` : ''}`;
}
