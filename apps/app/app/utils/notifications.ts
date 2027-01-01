// SPDX-License-Identifier: Elastic-2.0
import type { Schemas } from '@cashflut/api-client'

type Change = Schemas['PushSettingsInput']

export function notificationWriter(save: (change: Change) => Promise<unknown>) {
  let pending: Promise<unknown> = Promise.resolve()
  return (change: Change) => {
    const result = pending.then(() => save(change))
    pending = result.catch(() => undefined)
    return result
  }
}
