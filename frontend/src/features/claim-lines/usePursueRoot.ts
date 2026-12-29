/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useMutation, useQueryClient } from '@tanstack/react-query';
import { updateCase, type Case } from '../../api/cases';
import { caseQuery, invalidateCase } from '../../api/queries';

/** Sets the root ancestor a case pursues, or clears it with null. */
export function usePursueRoot(caseId: string) {
  const queryClient = useQueryClient();
  const save = useMutation({
    mutationFn: ({ current, rootId }: { current: Case; rootId: string | null }) =>
      updateCase(caseId, current.version, { pursued_root_person_id: rootId }),
    onSuccess: () => invalidateCase(queryClient, caseId),
  });

  async function reload() {
    await queryClient.fetchQuery({ ...caseQuery(caseId), staleTime: 0 });
    invalidateCase(queryClient, caseId);
    save.reset();
  }

  return { ...save, reload };
}
