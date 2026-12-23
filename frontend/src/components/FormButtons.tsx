/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Button, Group } from '@mantine/core';

interface FormButtonsProps {
  /** Leaves only a button to close the form. */
  readOnly: boolean;
  saving: boolean;
  submitLabel: string;
  onSubmit: () => void;
  onCancel: () => void;
}

/** The buttons at the foot of a form. */
export default function FormButtons({ readOnly, saving, submitLabel, onSubmit, onCancel }: FormButtonsProps) {
  return (
    <Group justify="flex-end">
      <Button variant="default" onClick={onCancel} disabled={saving}>{readOnly ? 'Close' : 'Cancel'}</Button>
      {!readOnly && <Button onClick={onSubmit} loading={saving}>{submitLabel}</Button>}
    </Group>
  );
}
