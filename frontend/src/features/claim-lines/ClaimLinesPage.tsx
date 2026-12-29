/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router-dom';
import { Title, Loader, Alert, Button, Group, Stack, Text } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import type { ClaimLine } from '../../api/claimlines';
import { caseQuery, claimLinesQuery, peopleQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { useCaseReadOnly } from '../cases/useCaseReadOnly';
import { personName } from '../people/personName';
import ClaimLinesTable from './ClaimLinesTable';
import ClaimLineFormModal from './ClaimLineFormModal';
import ClaimLineDeleteModal from './ClaimLineDeleteModal';
import PursuedRootSelect from './PursuedRootSelect';
import PursueRootModal from './PursueRootModal';
import { usePursueRoot } from './usePursueRoot';

export default function ClaimLinesPage() {
  const { caseId } = useParams<{ caseId: string }>();
  const readOnly = useCaseReadOnly(caseId!);
  const caseQ = useQuery(caseQuery(caseId!));
  const linesQuery = useQuery(claimLinesQuery(caseId!));
  const peopleQ = useQuery(peopleQuery(caseId!));
  const pursue = usePursueRoot(caseId!);

  const [formOpened, formHandlers] = useDisclosure(false);
  const [deleteOpened, deleteHandlers] = useDisclosure(false);
  const [replaceOpened, replaceHandlers] = useDisclosure(false);
  const [editing, setEditing] = useState<ClaimLine | null>(null);
  const [deleting, setDeleting] = useState<ClaimLine | null>(null);
  const [replacement, setReplacement] = useState<string | null>(null);

  function openForm(line: ClaimLine | null) {
    setEditing(line);
    formHandlers.open();
  }

  function openDelete(line: ClaimLine) {
    setDeleting(line);
    deleteHandlers.open();
  }

  const people = peopleQ.data?.items ?? [];
  const lines = linesQuery.data?.items ?? [];
  const currentRoot = caseQ.data?.pursued_root_person_id ?? null;
  const isLoading = caseQ.isLoading || linesQuery.isLoading || peopleQ.isLoading;
  const error = caseQ.error ?? linesQuery.error ?? peopleQ.error;
  // People come oldest first; their claim lines are grouped in the same order.
  const applicants = people.filter((p) => lines.some((l) => l.applicant_person_id === p.id));

  function setRoot(rootId: string | null) {
    pursue.mutate({ current: caseQ.data!, rootId });
  }

  // Asks first only when an ancestor already chosen would be replaced.
  function pursueLine(line: ClaimLine) {
    if (!currentRoot) return setRoot(line.root_person_id);
    setReplacement(line.root_person_id);
    replaceHandlers.open();
  }

  return (
    <>
      <Group justify="space-between" mb="md">
        <Title order={2}>Claim Lines</Title>
        {!readOnly && <Button onClick={() => openForm(null)} disabled={people.length === 0}>Add Claim Line</Button>}
      </Group>

      {!readOnly && peopleQ.data && people.length === 0 && (
        <Alert color="blue" mb="md">Add people to this case before creating claim lines.</Alert>
      )}

      {isLoading && <Loader />}
      <ErrorMessage error={error} title="Could not load claim lines" />

      {!isLoading && !error && (
        <>
          <ErrorMessage error={pursue.error} title="Could not change the root ancestor" onReload={pursue.reload} />
          <PursuedRootSelect
            lines={lines}
            people={people}
            value={currentRoot}
            readOnly={readOnly}
            saving={pursue.isPending}
            onChange={setRoot}
          />
          {lines.length === 0 && <Text c="dimmed">No claim lines yet.</Text>}
          <Stack gap="xl">
            {applicants.map((applicant) => (
              <div key={applicant.id}>
                <Title order={4} mb="xs">{personName(applicant.id, people)}</Title>
                <ClaimLinesTable
                  lines={lines.filter((l) => l.applicant_person_id === applicant.id)}
                  people={people}
                  rootChosen={currentRoot !== null}
                  onEdit={openForm}
                  onDelete={readOnly ? undefined : openDelete}
                  onPursue={readOnly ? undefined : pursueLine}
                  pursuing={pursue.isPending}
                />
              </div>
            ))}
          </Stack>
        </>
      )}

      <ClaimLineFormModal caseId={caseId!} record={editing} opened={formOpened} onClose={formHandlers.close} />
      <ClaimLineDeleteModal caseId={caseId!} record={deleting} opened={deleteOpened} onClose={deleteHandlers.close} />
      <PursueRootModal
        opened={replaceOpened}
        from={currentRoot ? personName(currentRoot, people) : ''}
        to={replacement ? personName(replacement, people) : ''}
        onConfirm={() => {
          replaceHandlers.close();
          setRoot(replacement);
        }}
        onClose={replaceHandlers.close}
      />
    </>
  );
}
