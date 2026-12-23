/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useQuery } from '@tanstack/react-query';
import { caseQuery } from '../../api/queries';

/**
 * Whether a case is archived, and so cannot be changed. The server refuses
 * every change to an archived case; this only decides which controls to offer.
 * It is true until the case has loaded, so controls never appear and then go.
 */
export function useCaseReadOnly(caseId: string): boolean {
  const { data } = useQuery(caseQuery(caseId));
  return data?.archived_at !== null;
}
