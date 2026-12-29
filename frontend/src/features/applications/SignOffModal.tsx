/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { Modal, Stack, Text, Textarea } from '@mantine/core';
import { signOffApplication, withdrawSignOff, type Application } from '../../api/applications';
import { applicationsQuery, invalidateCase } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import FormButtons from '../../components/FormButtons';
import { fieldErrors } from '../../lib/errors';
import LineWarnings from './LineWarnings';
import { applicantsNotEligible } from './options';

interface SignOffModalProps {
  caseId: string;
  /** An application ready for review, to sign off; or one signed off, to withdraw that. */
  record: Application | null;
  opened: boolean;
  onClose: () => void;
}

export default function SignOffModal(props: SignOffModalProps) {
  const { record, opened, onClose } = props;
  const signedOff = record?.status === 'ready_for_submission';
  return (
    <Modal opened={opened} onClose={onClose} title={signedOff ? 'Withdraw Sign-off' : 'Sign Off for Submission'}>
      {record && <SignOffBody {...props} record={record} />}
    </Modal>
  );
}

// The modal's content is unmounted when it closes, so each opening acts on the
// application as the user saw it.
function SignOffBody({ caseId, record, onClose }: SignOffModalProps & { record: Application }) {
  const queryClient = useQueryClient();
  const [base, setBase] = useState(record);
  const [note, setNote] = useState('');
  const signedOff = base.status === 'ready_for_submission';

  const save = useMutation({
    mutationFn: () => signedOff
      ? withdrawSignOff(caseId, base.id, base.version)
      : signOffApplication(caseId, base.id, base.version, note.trim() || null),
    onSuccess: () => {
      invalidateCase(queryClient, caseId);
      onClose();
    },
    // It may have been refused because the application changed, so show that.
    onError: () => invalidateCase(queryClient, caseId),
  });

  async function reload() {
    const { items } = await queryClient.fetchQuery({ ...applicationsQuery(caseId), staleTime: 0 });
    const fresh = items.find((a) => a.id === base.id);
    save.reset();
    // Someone else signed it off, withdrew it, or made it unready: there is
    // nothing left to confirm here.
    if (fresh?.status === base.status) setBase(fresh);
    else onClose();
  }

  return (
    <Stack>
      {signedOff ? (
        <Text>
          Withdraw the sign-off of <strong>{base.name}</strong>? It goes back to Ready for Review. The
          sign-off stays on record.
        </Text>
      ) : (
        <>
          <Text>
            Mark <strong>{base.name}</strong> as ready for submission? Your name and today's date are
            recorded. The sign-off ends if its applicants, claim lines or documents change.
          </Text>
          <LineWarnings app={base} />
          <Textarea
            label="Note"
            description={applicantsNotEligible(base).length > 0
              ? 'Say why it is ready even though a claim line is not eligible. Everyone sees this beside the status.'
              : 'Optional. Everyone sees this beside the status.'}
            value={note}
            onChange={(e) => setNote(e.currentTarget.value)}
            error={fieldErrors(save.error).note}
            required={applicantsNotEligible(base).length > 0}
            autosize
            minRows={2}
            data-autofocus
          />
        </>
      )}
      <ErrorMessage error={save.error} shownFields={['note']} onReload={reload} />
      <FormButtons
        readOnly={false}
        saving={save.isPending}
        submitLabel={signedOff ? 'Withdraw' : 'Sign Off'}
        onSubmit={() => save.mutate()}
        onCancel={onClose}
      />
    </Stack>
  );
}
