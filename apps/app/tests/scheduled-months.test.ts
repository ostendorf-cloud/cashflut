// SPDX-License-Identifier: Elastic-2.0
import { expect, it } from 'vitest'
import { scheduledMonths } from '../app/utils/scheduled-months'
it('shows overdue costs once and keeps future receipts in their month', () => {
  const cost = { name: 'Rent', income: false, amount: '900.00', due_on: '2026-05-31' }
  const receipt = { name: 'Salary', income: true, amount: '1000.00', due_on: '2026-07-01' }
  expect(scheduledMonths([{ month: '2026-06' }, { month: '2026-07' }], [receipt, cost])).toEqual([
    { month: '2026-06', items: [cost] },
    { month: '2026-07', items: [receipt] },
  ])
})
