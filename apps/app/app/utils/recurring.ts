// SPDX-License-Identifier: Elastic-2.0
import { reportSum } from './report'
import type { Contract, Schemas } from '@cashflut/api-client'
import type { RecurringFilter } from '~/composables/useQueries'

export type PaymentRow = Schemas['RecurringRow'] & { contract?: Contract; parts?: PaymentRow[] }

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
  categoryName: (id: string) => string = () => '',
) {
  const byId = new Map(contracts.map((c) => [c.id, c]))
  const rows: PaymentRow[] = []
  for (const row of report.rows ?? []) {
    if (row.estimate) continue
    if (row.direction === 'income' || row.user_id || row.person_id) {
      rows.push(row)
      continue
    }
    const contract = byId.get(row.id)
    if (contract) rows.push({ ...row, contract })
    byId.delete(row.id)
  }
  if (filter.direction === 'income') return rows
  const paidUp = new Set(report.paid_up_contract_ids)
  for (const c of byId.values()) {
    if (!c.ended && !paidUp.has(c.id)) continue
    const category_id = c.effective_category_id ?? c.category_id
    if (!matchesRecurring({ account_id: c.account_id, category_id }, filter)) continue
    rows.push({
      ...c,
      contract: c,
      direction: 'cost',
      account: accountName(c.account_id),
      category_id,
      category: category_id ? categoryName(category_id) : '',
      estimate: false,
      amount: filter.view === 'household' ? c.amount : c.my_amount,
      full_amount: c.amount,
      monthly: '',
      ends_on: c.ends_on ?? undefined,
      next_due_on: '',
    })
  }
  rows.sort((a, b) => {
    if (a.direction !== b.direction) return a.direction === 'cost' ? -1 : 1
    if (a.direction === 'income') return 0
    const sort = filter.sort ?? 'next'
    if (sort === 'next' && (!a.next_due_on || !b.next_due_on)) {
      return Number(!a.next_due_on) - Number(!b.next_due_on) || compare(a.id, b.id)
    }
    const field = sort === 'next' ? 'next_due_on' : sort
    const difference = field === 'amount' ? compareAmounts(a.amount, b.amount) : compare(a[field], b[field])
    return (filter.order === 'desc' ? -difference : difference) || compare(a.id, b.id)
  })
  return rows
}

function compare(a: string | bigint, b: string | bigint) {
  return a < b ? -1 : a > b ? 1 : 0
}

function compareAmounts(a: string, b: string) {
  const [left, fraction = ''] = a.split('.')
  const [right, other = ''] = b.split('.')
  return (
    compare(BigInt(left!), BigInt(right!)) ||
    compare(fraction.padEnd(other.length, '0'), other.padEnd(fraction.length, '0'))
  )
}

export function expenseTotal(total: Schemas['RecurringTotal']) {
  const cents = (value: string) => {
    const [units, fraction = ''] = value.split('.')
    return BigInt(units!) * 100n + BigInt(fraction.padEnd(2, '0').slice(0, 2))
  }
  const amount = cents(total.fixed) + cents(total.savings)
  return String(amount / 100n) + '.' + String(amount % 100n).padStart(2, '0')
}

export function groupedPayments(items: PaymentRow[], selected: unknown): PaymentRow[] {
  const groups = new Map<string, PaymentRow[]>()
  for (const row of items) {
    const id =
      row.interval === 'monthly'
        ? (row.household_destination_id ?? row.user_id ?? row.person_id ?? row.id)
        : row.id
    const parts = groups.get(id) ?? []
    parts.push(row)
    groups.set(id, parts)
  }
  return [...groups.values()].flatMap((parts) => {
    const first = parts.find((row) => row.id === selected) ?? parts[0]!
    const valued = parts.filter((row) => row.amount_eur || row.currency === 'EUR')
    if (parts.length === 1 || !valued.length) return parts
    return [
      {
        ...first,
        parts,
        amount_eur: reportSum(...valued.map((row) => row.amount_eur ?? row.amount)),
        monthly_eur: reportSum(...valued.map((row) => row.monthly_eur ?? row.monthly)),
      },
    ]
  })
}

export function matchesSpace(space: string, household: string | undefined, view: string) {
  return (space === household) === (view === 'household')
}

export function combinedSuggestions<C, I>(costs: C[], income: I[]) {
  return [...income, ...costs]
}
