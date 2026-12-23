/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { archiveCase, unarchiveCase, type Case } from '../../api/cases';
import { invalidateCase } from '../../api/queries';

/** Archives a case, or unarchives one that is archived. */
export function useArchiveCase() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (c: Case) => (c.archived_at ? unarchiveCase(c.id) : archiveCase(c.id)),
    // Refreshed after a refusal too: it means someone else got there first.
    onSettled: (_saved, _error, c) => invalidateCase(queryClient, c.id),
  });
}
