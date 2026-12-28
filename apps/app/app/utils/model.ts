// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import type { AiEntry } from '#ui/ai-settings'

/** Only an explicit replacement includes a credential in the request. */
export function modelInput(revision: string, entry: AiEntry): Schemas['AiDraft'] {
  return {
    revision,
    provider: entry.protocol,
    endpoint: entry.endpoint,
    model: entry.name,
    ...(entry.retain ? { action: 'keep' } : { action: 'replace', key: entry.key }),
  }
}
