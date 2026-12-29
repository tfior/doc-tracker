/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useParams, useSearchParams } from 'react-router-dom';
import { Loader, Select, Stack, Text, Title } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import type { ClaimLine } from '../../api/claimlines';
import type { ComparisonFilter } from '../../api/comparison';
import type { Document } from '../../api/documents';
import { applicationsQuery, claimLinesQuery, comparisonQuery, documentsQuery, peopleQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { useCaseReadOnly } from '../cases/useCaseReadOnly';
import DocumentFormModal from '../documents/DocumentFormModal';
import { personName } from '../people/personName';
import ComparisonGroupTable from './ComparisonGroupTable';

/** Compares recorded details for one claim line or application, never the whole case. */
export default function ComparisonPage() {
  const { caseId } = useParams<{ caseId: string }>();
  const readOnly = useCaseReadOnly(caseId!);
  const [params, setParams] = useSearchParams();
  const linesQ = useQuery(claimLinesQuery(caseId!));
  const appsQ = useQuery(applicationsQuery(caseId!));
  const peopleQ = useQuery(peopleQuery(caseId!));
  const docsQ = useQuery(documentsQuery(caseId!));

  const lines = linesQ.data?.items ?? [];
  const apps = appsQ.data?.items ?? [];
  const people = peopleQ.data?.items ?? [];

  // The choice is kept in the address, so it survives a reload and can be
  // shared. Without one, or once it is gone, a pursued claim line is shown.
  const chosen = filterFrom(params);
  const exists = chosen && [...lines, ...apps].some((x) => x.id === chosen.id);
  const fallback = lines.find((l) => l.pursued) ?? lines[0];
  const filter: ComparisonFilter | null = exists ? chosen
    : fallback ? { by: 'claim_line_id', id: fallback.id } : null;

  const comparison = useQuery({
    ...comparisonQuery(caseId!, filter ?? { by: 'claim_line_id', id: '' }),
    enabled: filter !== null,
    placeholderData: keepPreviousData,
  });

  const [docOpened, docHandlers] = useDisclosure(false);
  const [doc, setDoc] = useState<Document | null>(null);

  function openDocument(id: string) {
    const found = docsQ.data?.items.find((d) => d.id === id);
    if (!found) return;
    setDoc(found);
    docHandlers.open();
  }

  function lineLabel(l: ClaimLine) {
    const label = `${personName(l.applicant_person_id, people)}, from ${personName(l.root_person_id, people)}`;
    return l.pursued ? `${label} (pursued)` : label;
  }

  const isLoading = linesQ.isLoading || appsQ.isLoading || peopleQ.isLoading || comparison.isLoading;
  const error = linesQ.error ?? appsQ.error ?? peopleQ.error ?? docsQ.error ?? comparison.error;

  return (
    <>
      <Title order={2} mb="md">Comparison</Title>
      {isLoading && <Loader />}
      <ErrorMessage error={error} title="Could not load the comparison" />

      {!isLoading && !error && !filter && (
        <Text c="dimmed">Add a claim line to compare what its people's documents record.</Text>
      )}
      {!isLoading && !error && filter && (
        <Stack gap="lg">
          <Select
            label="Show"
            maw={480}
            data={[
              { group: 'Claim lines', items: lines.map((l) => ({ value: `claim_line_id:${l.id}`, label: lineLabel(l) })) },
              { group: 'Applications', items: apps.map((a) => ({ value: `application_id:${a.id}`, label: a.name })) },
            ].filter((g) => g.items.length > 0)}
            value={`${filter.by}:${filter.id}`}
            onChange={(v) => {
              const [by, id] = v?.split(':') ?? [];
              if (by && id) setParams({ [by]: id }, { replace: true });
            }}
            allowDeselect={false}
            searchable
          />
          {comparison.data?.people.length === 0 && (
            <Text c="dimmed">No one in this application has a claim line the case is pursuing.</Text>
          )}
          {!readOnly && comparison.data?.people.some((g) => g.documents.length > 0) && (
            <Text size="sm" c="dimmed">
              Move with the arrow keys or Tab. Type to fill or replace a cell, or press Enter or double-click to
              edit what is there. Esc undoes the cell. Each row is saved when you leave it.
            </Text>
          )}
          {comparison.data?.people.map((g) => (
            <ComparisonGroupTable key={g.person_id} caseId={caseId!} group={g} readOnly={readOnly} onOpenDocument={openDocument} />
          ))}
        </Stack>
      )}

      <DocumentFormModal caseId={caseId!} record={doc} opened={docOpened} onClose={docHandlers.close} />
    </>
  );
}

function filterFrom(params: URLSearchParams): ComparisonFilter | null {
  for (const by of ['claim_line_id', 'application_id'] as const) {
    const id = params.get(by);
    if (id) return { by, id };
  }
  return null;
}
