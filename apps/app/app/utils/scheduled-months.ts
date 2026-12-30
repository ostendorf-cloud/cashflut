// SPDX-License-Identifier: Elastic-2.0
import type { Schemas } from '@cashflut/api-client'

export function scheduledMonths(months: { month: string }[], payments: Schemas['ForecastPayment'][] = []) {
  return months
    .map(({ month }, index) => ({
      month,
      items: payments
        .filter((p) => p.due_on.slice(0, 7) === month || (index === 0 && p.due_on.slice(0, 7) < month))
        .sort((a, b) => a.due_on.localeCompare(b.due_on)),
    }))
    .filter((group) => group.items.length)
}
