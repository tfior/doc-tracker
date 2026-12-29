/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { Application } from '../../api/applications';
import type { Document } from '../../api/documents';
import { joinList } from '../../lib/text';

/** How many copies a document needs, and for which applications: "2 copies, for Boston and Chicago". */
export function copiesLabel(doc: Document, applications: Application[]): string {
  const names = applications.filter((a) => doc.used_by_application_ids.includes(a.id)).map((a) => a.name);
  if (doc.copies_required === 0) return 'Not used in any application';
  const copies = doc.copies_required === 1 ? '1 copy' : `${doc.copies_required} copies`;
  return names.length > 0 ? `${copies}, for ${joinList(names)}` : copies;
}
