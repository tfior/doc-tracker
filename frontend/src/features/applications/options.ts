/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

// Wording for what the server reports about an application. The rules are the
// server's; this file only names what it returns.

import type { Applicant, Application, ApplicationStatus, EndReason } from '../../api/applications';
import { claimStatusLabel } from '../claim-lines/options';

export const VENUE_TYPE_OPTIONS = [
  { value: 'consulate', label: 'Consulate' },
  { value: 'comune', label: 'Comune' },
  { value: 'court', label: 'Court' },
  { value: 'other', label: 'Other' },
];

/** "Consulate — Chicago", or just the type when no venue is named. */
export function venueLabel(app: Application): string {
  const type = VENUE_TYPE_OPTIONS.find((o) => o.value === app.venue_type)?.label ?? app.venue_type;
  return app.venue ? `${type} — ${app.venue}` : type;
}

export const APPLICATION_STATUS_LABELS: Record<ApplicationStatus, string> = {
  preparing: 'Preparing',
  ready_for_review: 'Ready for Review',
  ready_for_submission: 'Ready for Submission',
};

export const APPLICATION_STATUS_COLOR: Record<ApplicationStatus, string> = {
  preparing: 'gray',
  ready_for_review: 'blue',
  ready_for_submission: 'green',
};

export function applicantLabel(a: Applicant): string {
  return a.in_trash ? `${a.name} (in trash)` : a.name;
}

/** The applicants whose claim line is not marked eligible. Signing off then needs a note. */
export function applicantsNotEligible(app: Application) {
  return app.applicants.filter((a) => a.claim_line !== null && a.claim_line.status !== 'eligible');
}

/** Why a sign-off ended, for example "“Birth record” is no longer ready". */
export function endReasonLabel(r: EndReason): string {
  switch (r.code) {
    case 'applicant_added': return `${r.name} was added as an applicant`;
    case 'applicant_removed': return `${r.name} is no longer an applicant`;
    case 'claim_line_changed': return `${r.name}’s claim line changed`;
    case 'claim_line_status': return `${r.name}’s claim line became ${claimStatusLabel(r.status ?? '')}`;
    case 'document_added': return `“${r.name}” was added to its documents`;
    case 'document_removed': return `“${r.name}” is no longer one of its documents`;
    case 'document_not_ready': return `“${r.name}” is no longer ready`;
    default: return r.name ? `${r.code}: ${r.name}` : r.code;
  }
}
