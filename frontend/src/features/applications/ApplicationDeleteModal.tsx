/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useQuery, useQueryClient } from '@tanstack/react-query';
import { List, Loader, Text } from '@mantine/core';
import { deleteApplication, type Application } from '../../api/applications';
import { applicationsQuery, documentsQuery, invalidateCase } from '../../api/queries';
import ConfirmDeleteModal from '../../components/ConfirmDeleteModal';
import ErrorMessage from '../../components/ErrorMessage';
import { useVersionedDelete } from '../../components/useVersionedDelete';

interface ApplicationDeleteModalProps {
  caseId: string;
  record: Application | null;
  opened: boolean;
  onClose: () => void;
}

export default function ApplicationDeleteModal({ caseId, record, opened, onClose }: ApplicationDeleteModalProps) {
  const queryClient = useQueryClient();
  const documents = useQuery(documentsQuery(caseId));
  const d = useVersionedDelete({
    record, opened, onClose,
    remove: (a) => deleteApplication(caseId, a.id, a.version),
    load: async () => (await queryClient.fetchQuery({ ...applicationsQuery(caseId), staleTime: 0 })).items,
    onDeleted: () => invalidateCase(queryClient, caseId),
  });

  // Documents meant for this application alone lose that limit with it.
  const freed = (documents.data?.items ?? []).filter((doc) =>
    doc.limited_to_application_ids.length === 1 && doc.limited_to_application_ids[0] === d.current?.id);

  return (
    <ConfirmDeleteModal
      opened={opened}
      onClose={d.close}
      title="Delete Application"
      confirmLabel="Delete Permanently"
      onConfirm={d.confirm}
      canConfirm={documents.isSuccess}
      pending={d.pending}
      error={d.error}
      onReload={d.reload}
    >
      <Text>
        Permanently delete <strong>{d.current?.name}</strong> and its sign-offs? Applications do not go to
        the trash, so this cannot be undone. Its people and documents stay in the case.
      </Text>
      {documents.isLoading && <Loader size="sm" />}
      <ErrorMessage error={documents.error} title="Could not work out which documents this affects" />
      {freed.length > 0 && (
        <div>
          <Text>These documents are only for this application, and will be used in every other one that needs them:</Text>
          <List>{freed.map((doc) => <List.Item key={doc.id}>{doc.title}</List.Item>)}</List>
        </div>
      )}
    </ConfirmDeleteModal>
  );
}
