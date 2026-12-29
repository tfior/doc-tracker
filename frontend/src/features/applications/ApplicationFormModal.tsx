/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Modal } from '@mantine/core';
import { createApplication, updateApplication, type Application } from '../../api/applications';
import { applicationsQuery, invalidateCase, peopleQuery } from '../../api/queries';
import { changedFields } from '../../lib/changes';
import { useCaseReadOnly } from '../cases/useCaseReadOnly';
import { personOptions } from '../people/personName';
import ApplicationForm from './ApplicationForm';
import { applicationFormValues, applicationInput, type ApplicationFormValues } from './applicationFormValues';
import { applicantLabel } from './options';

interface ApplicationFormModalProps {
  caseId: string;
  /** The application to edit, or null to add one. */
  record: Application | null;
  opened: boolean;
  onClose: () => void;
}

export default function ApplicationFormModal(props: ApplicationFormModalProps) {
  const { caseId, record, opened, onClose } = props;
  const readOnly = useCaseReadOnly(caseId);
  return (
    <Modal opened={opened} onClose={onClose} title={record ? (readOnly ? 'Application' : 'Edit Application') : 'Add Application'}>
      <ApplicationFormBody {...props} />
    </Modal>
  );
}

// The modal's content is unmounted when it closes, so each opening starts from
// the record as it was when opened, and saves against that version.
function ApplicationFormBody({ caseId, record, onClose }: ApplicationFormModalProps) {
  const queryClient = useQueryClient();
  const readOnly = useCaseReadOnly(caseId);
  const people = useQuery(peopleQuery(caseId)).data?.items ?? [];
  const [base, setBase] = useState(record);

  const save = useMutation({
    mutationFn: async (values: ApplicationFormValues) => {
      if (!base) return createApplication(caseId, applicationInput(values));
      const input = changedFields(applicationInput(applicationFormValues(base)), applicationInput(values));
      if (Object.keys(input).length === 0) return base;
      return updateApplication(caseId, base.id, base.version, input);
    },
    onSuccess: () => {
      invalidateCase(queryClient, caseId);
      onClose();
    },
  });

  async function reload() {
    const { items } = await queryClient.fetchQuery({ ...applicationsQuery(caseId), staleTime: 0 });
    const fresh = items.find((a) => a.id === base!.id);
    save.reset();
    if (fresh) setBase(fresh);
    else onClose();
  }

  // An applicant in the trash is not in the people list, but stays an applicant.
  const applicantOptions = [
    ...personOptions(people),
    ...(base?.applicants ?? [])
      .filter((a) => !people.some((p) => p.id === a.person_id))
      .map((a) => ({ value: a.person_id, label: applicantLabel(a) })),
  ];

  return (
    <ApplicationForm
      key={base?.version ?? 'new'}
      initial={applicationFormValues(base)}
      isNew={!base}
      readOnly={readOnly}
      applicantOptions={applicantOptions}
      saving={save.isPending}
      error={save.error}
      onSubmit={(values) => save.mutate(values)}
      onCancel={onClose}
      onReload={reload}
    />
  );
}
