// SPDX-License-Identifier: Elastic-2.0

import {
  combinedSuggestions,
  groupedPayments,
  matchesSpace,
  paymentRows,
  type PaymentRow,
} from '../app/utils/recurring'
import { describe, expect, it } from 'vitest'
import type { Contract, ContractSuggestion } from '@cashflut/api-client'
import {
  bookingForm,
  contractForm,
  contractInput,
  emptyContract,
  suggestionForm,
} from '../app/utils/contract'

const accounts = [
  { id: 'euro', currency: 'EUR' },
  { id: 'dollar', currency: 'USD' },
]

const contract: Contract = {
  id: 'c',
  space_id: 's',
  account_id: 'euro',
  name: 'Phone',
  amount: '12.9900',
  my_amount: '12.99',
  currency: 'EUR',
  interval: 'monthly',
  next_due_on: '2026-02-05',
  notice_count: 3,
  notice_unit: 'month',
  ends_on: '2026-12-31',
  renewal_months: 12,
  price_note: 'Raised in January',
  saving: false,
  counterparty_name: 'Phone Ltd',
  counterparty_iban: 'DE02120300000000202051',
  last_charge_on: '2026-01-05',
  cancel_by: '2026-09-30',
  ended: false,
}

describe('the form of a contract', () => {
  it('sends a contract as it was read', () => {
    const { input, errors } = contractInput('de-DE', contractForm('de-DE', contract), accounts)
    expect(errors).toEqual({})
    const { id, space_id, my_amount, last_charge_on, cancel_by, ended, ...values } = contract
    expect(input).toEqual({ ...values, amount: '12.99' })
  })

  it('preserves a custom schedule and rejects a fractional count', () => {
    const form = contractForm('en-US', {
      ...contract,
      interval: 'custom',
      interval_count: 2,
      interval_unit: 'week',
    })
    expect(contractInput('en-US', form, accounts).input).toMatchObject({
      interval_count: 2,
      interval_unit: 'week',
    })
    form.interval_count = '1.5'
    expect(contractInput('en-US', form, accounts).errors.interval_count).toBeTruthy()
  })
  it('confirms a suggestion with its values', () => {
    const suggestion: ContractSuggestion = {
      id: 't',
      space_id: 's',
      account_id: 'euro',
      name: 'x'.repeat(150),
      counterparty_name: 'x'.repeat(150),
      counterparty_iban: '',
      amount: '7.0000',
      currency: 'CHF',
      interval: 'yearly',
      charges: 2,
      last_charge_on: '2026-01-05',
      next_due_on: '2027-01-05',
      unconfirmed: true,
      saving: true,
    }
    const { input } = contractInput('en-US', suggestionForm('en-US', suggestion), accounts)
    expect(input).toMatchObject({ amount: '7.00', currency: 'CHF', interval: 'yearly', saving: true })
    expect(input?.name).toHaveLength(100)
  })

  it('refuses a due date more than 10 years back', () => {
    const form = { ...contractForm('en-US', contract), next_due_on: '1925-01-01' }
    expect(contractInput('en-US', form, accounts).errors.next_due_on).toBe('contracts.error.dueTooOld')
  })

  it('takes the currency of the account by hand and after a change of the account', () => {
    const form = {
      ...emptyContract(),
      account_id: 'dollar',
      name: 'a',
      amount: '1',
      next_due_on: '2026-01-01',
    }
    expect(contractInput('en-US', form, accounts).input?.currency).toBe('USD')
    const moved = { ...contractForm('en-US', contract), account_id: 'dollar' }
    expect(contractInput('en-US', moved, accounts).input?.currency).toBe('USD')
  })

  it('leaves out an empty notice period and a renewal that is off', () => {
    const form = { ...contractForm('en-US', contract), notice_count: '', renews: false, ends_on: '' }
    expect(contractInput('en-US', form, accounts).input).toMatchObject({
      notice_count: null,
      notice_unit: null,
      ends_on: null,
      renewal_months: null,
    })
  })

  it('names every field that is wrong', () => {
    const form = {
      ...emptyContract(),
      amount: '0',
      notice_count: '366',
      counterparty_iban: 'DE-1',
      renews: true,
    }
    const { input, errors } = contractInput('en-US', { ...form, renewal_months: '0' }, accounts)
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual([
      'account_id',
      'amount',
      'counterparty_iban',
      'ends_on',
      'name',
      'next_due_on',
      'notice_count',
      'renewal_months',
    ])
  })
})

it('keeps the booking amount exact and leaves an unknown interval open', () => {
  const booking = { ...contract, booking_date: '2026-03-05', amount: '-12.3456' }
  const form = bookingForm('de-DE', booking)
  expect(form.interval).toBe('')
  expect(contractInput('de-DE', form, accounts).errors.interval).toBe('form.required')
  expect(contractInput('de-DE', bookingForm('de-DE', booking, 'quarterly'), accounts).input).toMatchObject({
    amount: '12.3456',
    interval: 'quarterly',
    next_due_on: booking.booking_date,
  })
})

describe('recurring rows', () => {
  it('keeps paid-up contracts in scope without adding another installment', () => {
    const paid = { ...contract, renewal_months: null, next_due_on: '2027-01-15' }
    const report = { groups: [], totals: [], dismissed: [], rows: [], paid_up_contract_ids: [paid.id] }
    expect(paymentRows(report, [paid], {}, () => 'Cash')).toMatchObject([
      { contract: paid, monthly: '', next_due_on: '' },
    ])
    expect(paymentRows(report, [paid], { direction: 'income' }, () => 'Cash')).toEqual([])
  })

  it('keeps ended contracts but never restores an active cost omitted by the report', () => {
    const ended = { ...contract, id: 'ended', ended: true }
    const omitted = { ...contract, counterparty_iban: '', effective_category_id: 'food' }
    const report = { groups: [], totals: [], dismissed: [], rows: [] }
    const items = [ended, omitted]
    expect(paymentRows(report, items, {}, () => 'Cash').map((row) => row.monthly)).toEqual([''])
    expect(paymentRows(report, items, { category: 'food' }, () => 'Cash')).toEqual([])
    expect(paymentRows(report, items, { category: 'unsorted' }, () => 'Cash')).toMatchObject([
      { next_due_on: '' },
    ])
    expect(paymentRows(report, items, { direction: 'income' }, () => 'Cash')).toEqual([])
    expect(paymentRows(report, items, { account_id: 'dollar' }, () => 'Cash')).toEqual([])
  })
})

it('merges ended costs with reported costs for each sort and scope', () => {
  const zebra = { ...contract, id: 'b', name: 'Zebra' }
  const alpha = {
    ...contract,
    id: 'a',
    name: 'Alpha',
    ended: true,
    my_amount: '0.00',
    amount: '100.00',
    effective_category_id: 'food',
    next_due_on: '2026-01-01',
  }
  const last = { ...zebra, id: 'c', ended: true }
  const report = {
    groups: [],
    totals: [],
    dismissed: [],
    rows: [
      {
        ...zebra,
        ends_on: zebra.ends_on ?? undefined,
        account: 'Cash',
        direction: 'cost' as const,
        amount: '12.99',
        full_amount: zebra.amount,
        monthly: '12.99',
        estimate: false,
        category: 'Bills',
      },
    ],
  }
  for (const sort of ['name', 'amount', 'category', 'next'] as const) {
    for (const order of ['asc', 'desc'] as const) {
      const rows = paymentRows(
        report,
        [zebra, last, alpha],
        { sort, order },
        () => 'Cash',
        () => 'Food',
      )
      const expected = {
        name: ['abc', 'bca'],
        amount: ['abc', 'bca'],
        category: ['cba', 'abc'],
        next: ['bac', 'bac'],
      }
      expect(rows.map((row) => row.id).join('')).toBe(expected[sort][order === 'asc' ? 0 : 1])
    }
  }
  expect(
    paymentRows(
      report,
      [alpha, zebra],
      { view: 'household', sort: 'amount' },
      () => 'Cash',
      () => 'Food',
    ).map((row) => row.id),
  ).toEqual(['b', 'a'])
})

it('keeps scheduled contributions without a private contract read-only', () => {
  const entry = {
    ...contract,
    ends_on: undefined,
    direction: 'cost' as const,
    user_id: 'member',
    full_amount: '800',
    amount: '800',
    monthly: '800',
    estimate: false,
    category: '',
    account: 'Joint',
  }
  const report = { groups: [], totals: [], dismissed: [], rows: [entry] }
  const rows = paymentRows(report, [], {}, () => 'Joint')
  expect(rows).toEqual([entry])
  expect(rows[0]?.contract).toBeUndefined()
})

describe('grouped household payments', () => {
  it.each([
    ['EUR', '20.00', '30.00'],
    ['USD', '16.00', '26.00'],
    ['USD', undefined, '10.00'],
  ])('adds valued parts with %s and %s EUR', (currency, value, total) => {
    const parts = [
      {
        id: 'a',
        currency: 'EUR',
        amount: '10.00',
        monthly: '10.00',
        amount_eur: '10.00',
        monthly_eur: '10.00',
      },
      { id: 'b', currency, amount: '20.00', monthly: '20.00', amount_eur: value, monthly_eur: value },
    ].map((row) => ({ ...row, household_destination_id: 'home', interval: 'monthly' }) as PaymentRow)
    expect(groupedPayments(parts, 'b')).toMatchObject([
      { id: 'b', amount_eur: total, monthly_eur: total, parts },
    ])
  })
})

it('separates active, ended and suggested items independently of counting', () => {
  const items = ['home', 'own', 'own', 'home']
  for (const view of ['person', 'household']) {
    expect(items.filter((id) => matchesSpace(id, 'home', view))).toEqual(
      view === 'person' ? ['own', 'own'] : ['home', 'home'],
    )
  }
  expect(matchesSpace('own', undefined, 'person')).toBe(true)
})

it('counts pending and hidden income and costs separately in each space', () => {
  const costs = [
    { space: 'own', hidden: false },
    { space: 'home', hidden: true },
    { space: 'own', hidden: true },
  ]
  const income = [
    { space: 'home', hidden: false },
    { space: 'own', hidden: false },
    { space: 'own', hidden: true },
  ]
  const count = (view: string, hidden: boolean) => {
    const visible = (item: (typeof costs)[number]) =>
      item.hidden === hidden && matchesSpace(item.space, 'home', view)
    return combinedSuggestions(costs.filter(visible), income.filter(visible)).length
  }
  expect([count('person', false), count('person', true)]).toEqual([2, 2])
  expect([count('household', false), count('household', true)]).toEqual([1, 1])
  expect(matchesSpace('own', undefined, 'person')).toBe(true)
})
