// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from 'vitest'
import type { Account } from '@cashflut/api-client'
import { groupAccounts, orderedRows, totals, type Preferences } from '../app/composables/useAccountOrder'

function account(kind: Account['kind'], amount = '10', id: string = kind, currency = 'EUR') {
  return { kind, id, name: 'Same', balances: [{ currency, balance: amount ? { amount } : null }] } as Account
}
const all = (['current', 'card', 'cash', 'savings', 'fixed_term', 'depot', 'loan', 'other'] as const).map(
  (k) => account(k),
)
const settings: Preferences = { revision: 0, selected: 'kind', sort: 'name', arrangements: [] }
const group = (items: Account[], v = settings) =>
  groupAccounts(items, v, (key) => key, 'en').map((g) => g.items.map((a) => a.id))
test('uses all kind buckets and stable ties', () => {
  expect(group(all)).toEqual([
    ['card', 'cash', 'current'],
    ['fixed_term', 'savings'],
    ['depot'],
    ['loan'],
    ['other'],
  ])
  expect(
    group([account('cash', ''), account('current', '-20'), account('card', '1')], {
      ...settings,
      sort: 'amount',
    })[0],
  ).toEqual(['card', 'current', 'cash'])
})
test('keeps new accounts under a renamed bucket and uses unsorted for deleted targets', () => {
  const ids = group(all, {
    ...settings,
    selected: 'one',
    sort: 'manual',
    arrangements: [
      {
        id: 'one',
        name: 'A',
        groups: [{ id: 'g', name: 'New', bucket: 'daily', accounts: ['loan'] }],
        unsorted: ['cash'],
      },
    ],
  })
  expect(ids).toEqual([
    ['loan', 'card', 'current'],
    ['cash', 'depot', 'fixed_term', 'other', 'savings'],
  ])
  for (const month of ['2026-01', '2026-02']) {
    const rows = ['old', 'cash', 'missing', 'loan'].map((id) => ({ id, month }))
    expect(orderedRows(rows, ids.flat()).map((a) => a.id)).toEqual(['loan', 'cash', 'old', 'missing'])
  }
})
test('counts signed cards and negative loans exactly and flags missing amounts', () => {
  const multi = account('card', '999999999999999.9999')
  multi.balances.push(...account('card', '-2', 'b', 'USD').balances)
  expect(
    totals([
      multi,
      account('card', '-0.0001'),
      account('loan', '10'),
      account('loan', '-10'),
      account('cash', '', 'c', 'XXX'),
    ]),
  ).toEqual({
    incomplete: true,
    amounts: [
      { currency: 'EUR', value: '999999999999979.9998' },
      { currency: 'USD', value: '-2.0000' },
    ],
  })
  expect(totals([account('cash', '')]).amounts).toEqual([])
})

test('separates bank countries and keeps unassigned and shared rows', () => {
  const a = account('card'),
    b = account('cash'),
    c = account('loan')
  a.institution = { name: 'Sample', country: 'DE' }
  b.institution = { name: 'Sample', country: 'AT' }
  a.space = { kind: 'household' } as Account['space']
  b.space = c.space = { kind: 'personal' } as Account['space']
  expect(group([a, b, c], { ...settings, selected: 'bank' })).toEqual([['cash'], ['card'], ['loan']])
  expect(group([a, b, c], { ...settings, selected: 'space' })).toEqual([['cash', 'loan'], ['card']])
})

test('combines dated EUR values and flags unvalued balances', () => {
  const usd = account('current', '125', 'a', 'USD')
  const eur = account('loan', '10')
  const unknown = account('cash', '100', 'b', 'XXX')
  usd.balances[0]!.balance!.amount_eur = '100.00'
  eur.balances[0]!.balance!.amount_eur = '10.00'
  expect(totals([usd, eur, unknown], true)).toEqual({
    incomplete: true,
    amounts: [{ currency: 'EUR', value: '90.0000' }],
  })
  expect(totals([unknown], true)).toEqual({ incomplete: true, amounts: [] })
})
