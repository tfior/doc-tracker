/* This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/. */

import { Badge, Stack, Text, Tooltip } from '@mantine/core';
import type { Document } from '../../api/documents';
import { READINESS_COLOR, READINESS_LABELS, outsidePacketLabel, reasonLabel } from './readiness';

/** A document's readiness, with the reasons it is not ready on hover; or why it has none. */
export default function ReadinessBadge({ doc }: { doc: Document }) {
  const r = doc.readiness;
  if (!r) return <Badge color="gray" variant="outline" size="xs">{outsidePacketLabel(doc)}</Badge>;
  const badge = <Badge color={READINESS_COLOR[r.status]} size="xs">{READINESS_LABELS[r.status]}</Badge>;
  if (r.reasons.length === 0) return badge;
  return (
    <Tooltip multiline w={240} label={<Stack gap={2}>{r.reasons.map((c) => <Text key={c} size="xs">{reasonLabel(c)}</Text>)}</Stack>}>
      {badge}
    </Tooltip>
  );
}
