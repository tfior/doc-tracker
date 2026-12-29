/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Button, Group, Modal, Stack, Text } from '@mantine/core';

interface PursueRootModalProps {
  opened: boolean;
  /** The name of the ancestor the case pursues now. */
  from: string;
  /** The name of the ancestor to pursue instead. */
  to: string;
  onConfirm: () => void;
  onClose: () => void;
}

/** Confirms replacing the case's root ancestor from a claim line. */
export default function PursueRootModal({ opened, from, to, onConfirm, onClose }: PursueRootModalProps) {
  return (
    <Modal opened={opened} onClose={onClose} title="Change Root Ancestor">
      <Stack>
        <Text>
          This case is pursuing <strong>{from}</strong>. Pursue <strong>{to}</strong> instead? Every claim line is
          kept, with its status and notes.
        </Text>
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>Cancel</Button>
          <Button onClick={onConfirm}>Pursue {to}</Button>
        </Group>
      </Stack>
    </Modal>
  );
}
