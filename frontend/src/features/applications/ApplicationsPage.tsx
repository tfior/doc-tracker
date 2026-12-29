/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router-dom';
import { Button, Group, Loader, Stack, Text, Title } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import type { Application } from '../../api/applications';
import type { Document } from '../../api/documents';
import { applicationsQuery, documentsQuery, peopleQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { useCaseReadOnly } from '../cases/useCaseReadOnly';
import DocumentFormModal from '../documents/DocumentFormModal';
import ApplicationCard from './ApplicationCard';
import ApplicationDeleteModal from './ApplicationDeleteModal';
import ApplicationFormModal from './ApplicationFormModal';
import SignOffModal from './SignOffModal';

export default function ApplicationsPage() {
  const { caseId } = useParams<{ caseId: string }>();
  const readOnly = useCaseReadOnly(caseId!);
  const appsQ = useQuery(applicationsQuery(caseId!));
  const docsQ = useQuery(documentsQuery(caseId!));
  const peopleQ = useQuery(peopleQuery(caseId!));

  const [formOpened, formHandlers] = useDisclosure(false);
  const [deleteOpened, deleteHandlers] = useDisclosure(false);
  const [signOffOpened, signOffHandlers] = useDisclosure(false);
  const [docOpened, docHandlers] = useDisclosure(false);
  const [selected, setSelected] = useState<Application | null>(null);
  const [doc, setDoc] = useState<Document | null>(null);

  function openFor(app: Application | null, open: () => void) {
    setSelected(app);
    open();
  }

  const isLoading = appsQ.isLoading || docsQ.isLoading || peopleQ.isLoading;
  const error = appsQ.error ?? docsQ.error ?? peopleQ.error;

  return (
    <>
      <Group justify="space-between" mb="md">
        <Title order={2}>Applications</Title>
        {!readOnly && <Button onClick={() => openFor(null, formHandlers.open)}>Add Application</Button>}
      </Group>

      {isLoading && <Loader />}
      <ErrorMessage error={error} title="Could not load applications" />

      {!isLoading && !error && (
        <Stack gap="lg">
          {appsQ.data!.items.length === 0 && <Text c="dimmed">No applications yet.</Text>}
          {appsQ.data!.items.map((app) => (
            <ApplicationCard
              key={app.id}
              app={app}
              documents={docsQ.data!.items}
              people={peopleQ.data!.items}
              readOnly={readOnly}
              onEdit={() => openFor(app, formHandlers.open)}
              onDelete={() => openFor(app, deleteHandlers.open)}
              onSignOff={() => openFor(app, signOffHandlers.open)}
              onOpenDocument={(d) => {
                setDoc(d);
                docHandlers.open();
              }}
            />
          ))}
        </Stack>
      )}

      <ApplicationFormModal caseId={caseId!} record={selected} opened={formOpened} onClose={formHandlers.close} />
      <ApplicationDeleteModal caseId={caseId!} record={selected} opened={deleteOpened} onClose={deleteHandlers.close} />
      <SignOffModal caseId={caseId!} record={selected} opened={signOffOpened} onClose={signOffHandlers.close} />
      <DocumentFormModal caseId={caseId!} record={doc} opened={docOpened} onClose={docHandlers.close} />
    </>
  );
}
