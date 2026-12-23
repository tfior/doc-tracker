/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { Title, Loader, Button, Group } from '@mantine/core';
import { useDebouncedValue, useDisclosure } from '@mantine/hooks';
import type { Case, CaseFilter } from '../../api/cases';
import { casesQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import CaseFilters from './CaseFilters';
import CaseTable from './CaseTable';
import CaseFormModal from './CaseFormModal';
import CaseDeleteModal from './CaseDeleteModal';
import { useArchiveCase } from './useArchiveCase';

export default function CaseListPage() {
  const navigate = useNavigate();
  const { filter, setFilter } = useCaseFilter();
  // The title is searched once typing pauses, not on every key.
  const [q] = useDebouncedValue(filter.q.trim(), 250);
  const { data, isLoading, error } = useQuery({
    ...casesQuery({ ...filter, q }),
    placeholderData: keepPreviousData,
  });

  const [formOpened, formHandlers] = useDisclosure(false);
  const [deleteOpened, deleteHandlers] = useDisclosure(false);
  const [editing, setEditing] = useState<Case | null>(null);
  const [deleting, setDeleting] = useState<Case | null>(null);
  const archive = useArchiveCase();

  function openForm(c: Case | null) {
    setEditing(c);
    formHandlers.open();
  }

  function openDelete(c: Case) {
    setDeleting(c);
    deleteHandlers.open();
  }

  const failed = archive.variables;

  return (
    <>
      <Group justify="space-between" mb="md">
        <Title order={2}>Cases</Title>
        <Button onClick={() => openForm(null)}>New Case</Button>
      </Group>
      <CaseFilters filter={filter} onChange={setFilter} />

      {isLoading && <Loader />}
      <ErrorMessage error={error} title="Could not load cases" />
      <ErrorMessage
        error={archive.error}
        title={failed && `Could not ${failed.archived_at ? 'unarchive' : 'archive'} ${failed.title}`}
      />
      {data && (
        <CaseTable
          cases={data.items}
          emptyText={emptyText(filter)}
          archivingId={archive.isPending ? archive.variables.id : undefined}
          onEdit={openForm}
          onArchive={(c) => archive.mutate(c)}
          onDelete={openDelete}
        />
      )}

      <CaseFormModal
        record={editing}
        opened={formOpened}
        onClose={formHandlers.close}
        onCreated={(c) => navigate(`/cases/${c.id}`)}
      />
      <CaseDeleteModal record={deleting} opened={deleteOpened} onClose={deleteHandlers.close} />
    </>
  );
}

// The filter is kept in the URL, so going back from a case returns to the same
// list. It is held in state as well, so typing is not delayed by navigation.
function useCaseFilter() {
  const [params, setParams] = useSearchParams();
  const [filter, setState] = useState<CaseFilter>(() => ({
    q: params.get('q') ?? '',
    status: params.get('status') ?? '',
    archived: params.get('archived') === 'true',
  }));

  function setFilter(next: CaseFilter) {
    setState(next);
    setParams({
      ...(next.q && { q: next.q }),
      ...(next.status && { status: next.status }),
      ...(next.archived && { archived: 'true' }),
    }, { replace: true });
  }

  return { filter, setFilter };
}

function emptyText(filter: CaseFilter): string {
  if (filter.q.trim() || filter.status) return 'No cases match.';
  return filter.archived ? 'No archived cases.' : 'No cases yet.';
}
