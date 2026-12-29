/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { ReactNode } from 'react';

/** The parts that are present, separated by commas. */
export function joinParts(parts: ReactNode[]): ReactNode[] {
  return parts.filter(Boolean).flatMap((part, i) => (i === 0 ? [part] : [', ', part]));
}
