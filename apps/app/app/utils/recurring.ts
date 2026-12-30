// SPDX-License-Identifier: Elastic-2.0
import type { Contract, Schemas } from '@cashflut/api-client'
import type { RecurringFilter } from '~/composables/useQueries'

export type PaymentRow = Schemas['RecurringRow'] & { contract?: Contract }

export function matchesRecurring(
  item: { account_id: string; category_id?: string },
  filter: RecurringFilter,
) {
  return (
    (!filter.account_id || item.account_id === filter.account_id) &&
    (!filter.category || (item.category_id ?? 'unsorted') === filter.category)
  )
}

export function paymentRows(
  report: Schemas['RecurringReport'],
  contracts: Contract[],
  filter: RecurringFilter,
  accountName: (id: string) => string,
) {
  const byId = new Map(contracts.map((c) => [c.id, c]))
  const rows: PaymentRow[] = []
  for (const row of report.rows ?? []) {
    if (row.estimate) continue
    if (row.direction === 'income') {
      rows.push(row)
      continue
    }
    const contract = byId.get(row.id)
    if (contract) rows.push({ ...row, contract })
    byId.delete(row.id)
  }
  if (filter.direction === 'income') return rows
  for (const c of byId.values()) {
    const category_id = c.effective_category_id ?? c.category_id
    if (!matchesRecurring({ account_id: c.account_id, category_id }, filter)) continue
    const final = c.ended || (c.ends_on && !c.renewal_months && c.next_due_on > c.ends_on)
    rows.push({
      ...c,
      contract: c,
      direction: 'cost',
      account: accountName(c.account_id),
      category_id,
      category: '',
      estimate: false,
      amount: filter.view === 'household' ? c.amount : c.my_amount,
      full_amount: c.amount,
      monthly: '',
      ends_on: c.ends_on ?? undefined,
      next_due_on: final ? '' : c.next_due_on,
    })
  }
  if (filter.sort === 'next' || !filter.sort) {
    rows.sort((a, b) => {
      if (!a.next_due_on || !b.next_due_on) return Number(!a.next_due_on) - Number(!b.next_due_on)
      return (
        (filter.order === 'desc' ? -1 : 1) * a.next_due_on.localeCompare(b.next_due_on) ||
        a.id.localeCompare(b.id)
      )
    })
  }
  return rows
}

export function expenseTotal(total: Schemas['RecurringTotal']) {
  const cents = (value: string) => {
    const [units, fraction = ''] = value.split('.')
    return BigInt(units!) * 100n + BigInt(fraction.padEnd(2, '0').slice(0, 2))
  }
  const amount = cents(total.fixed) + cents(total.savings)
  return String(amount / 100n) + '.' + String(amount % 100n).padStart(2, '0')
}
