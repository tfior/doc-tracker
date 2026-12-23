/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { useQuery } from '@tanstack/react-query';
import { Alert, Button, Group, Stack, Text } from '@mantine/core';
import { caseQuery } from '../../api/queries';
import ErrorMessage from '../../components/ErrorMessage';
import { formatTimestampDate } from '../../lib/dates';
import { useArchiveCase } from './useArchiveCase';

/** Shown on every page of an archived case; nothing for any other case. */
export default function ArchivedBanner({ caseId }: { caseId: string }) {
  const { data } = useQuery(caseQuery(caseId));
  const unarchive = useArchiveCase();
  if (!data?.archived_at) return null;

  return (
    <Stack gap="xs" mb="md">
      <Alert color="gray" title="Archived">
        <Group justify="space-between">
          <Text size="sm">
            This case was archived on {formatTimestampDate(data.archived_at)}. It can be read but not changed.
          </Text>
          <Button size="xs" variant="default" loading={unarchive.isPending} onClick={() => unarchive.mutate(data)}>
            Unarchive
          </Button>
        </Group>
      </Alert>
      <ErrorMessage error={unarchive.error} title="Could not unarchive this case" />
    </Stack>
  );
}
