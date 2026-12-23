/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import type { ReactNode } from 'react';
import { Fieldset, Stack } from '@mantine/core';
import classes from './FormFields.module.css';

interface FormFieldsProps {
  /** Shows the values without letting them be changed. */
  readOnly: boolean;
  children: ReactNode;
}

/** A form's fields. */
export default function FormFields({ readOnly, children }: FormFieldsProps) {
  return (
    <Fieldset variant="unstyled" disabled={readOnly} className={readOnly ? classes.readOnly : undefined}>
      <Stack>{children}</Stack>
    </Fieldset>
  );
}
