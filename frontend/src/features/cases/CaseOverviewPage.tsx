/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useQuery } from '@tanstack/react-query';
import { useParams } from 'react-router-dom';
import { Title, Text, Loader, Group, Badge, Stack, Button } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { applicationsQuery, caseQuery, documentsQuery, lifeEventsQuery, peopleQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { CASE_STATUS_COLOR, caseStatusLabel } from './options';
import { useArchiveCase } from './useArchiveCase';
import ApplicationsSummaryCard from './ApplicationsSummaryCard';
import CaseFormModal from './CaseFormModal';
import ClaimLineSummaryCard from './ClaimLineSummaryCard';
import EventsMissingDocumentsCard from './EventsMissingDocumentsCard';
import DocumentProgressCard from './DocumentProgressCard';
import OutstandingDocumentsCard from './OutstandingDocumentsCard';

export default function CaseOverviewPage() {
  const { caseId } = useParams<{ caseId: string }>();
  const detailQuery = useQuery(caseQuery(caseId!));
  const eventsQuery = useQuery(lifeEventsQuery(caseId!));
  const docsQuery = useQuery(documentsQuery(caseId!));
  const appsQuery = useQuery(applicationsQuery(caseId!));
  const people = useQuery(peopleQuery(caseId!)).data?.items ?? [];
  const [editOpened, editHandlers] = useDisclosure(false);
  const archive = useArchiveCase();

  if (detailQuery.isLoading) return <Loader />;
  if (detailQuery.error) return <ErrorMessage error={detailQuery.error} title="Could not load this case" />;

  const detail = detailQuery.data!;

  return (
    <>
      <Stack gap="lg">
        <Group justify="space-between" align="flex-start">
          <div>
            <Title order={2}>{detail.title}</Title>
            <Text c="dimmed" size="sm" mt={4}>Case Overview</Text>
          </div>
          <Group gap="xs">
            <Badge size="lg" color={CASE_STATUS_COLOR[detail.status] ?? 'gray'}>
              {caseStatusLabel(detail.status)}
            </Badge>
            {!detail.archived_at && (
              <>
                <Button size="xs" variant="default" onClick={editHandlers.open}>Edit</Button>
                <Button size="xs" variant="default" loading={archive.isPending} onClick={() => archive.mutate(detail)}>
                  Archive
                </Button>
              </>
            )}
          </Group>
        </Group>
        <ErrorMessage error={archive.error} title="Could not archive this case" />
        {detail.notes && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{detail.notes}</Text>}

        <Group align="flex-start">
          <DocumentProgressCard progress={detail.progress} />
          <ClaimLineSummaryCard summary={detail.claim_line_summary} />
        </Group>
        <ErrorMessage error={appsQuery.error} title="Could not load applications" />
        {appsQuery.data && <ApplicationsSummaryCard caseId={caseId!} applications={appsQuery.data.items} />}
        <ErrorMessage error={docsQuery.error} title="Could not load documents" />
        {docsQuery.data && <OutstandingDocumentsCard documents={docsQuery.data.items} people={people} />}
        <ErrorMessage error={eventsQuery.error} title="Could not load life events" />
        {eventsQuery.data && <EventsMissingDocumentsCard events={eventsQuery.data.items} people={people} />}
      </Stack>

      <CaseFormModal record={detail} opened={editOpened} onClose={editHandlers.close} />
    </>
  );
}
