// SPDX-License-Identifier: Elastic-2.0
import { expect, it } from 'vitest'
import { repaymentInput } from '../app/utils/repayment'

const payment = { id: 'payment', space_id: 'shared', amount: '120', currency: 'EUR' }
const purchase = { id: 'purchase', space_id: 'own', amount: '-60', currency: 'EUR' }
it('uses the personal space in either direction and preserves decimals', () => {
  const want = {
    space_id: 'own',
    payment_id: 'payment',
    parts: [{ purchase_id: 'purchase', amount: '12.34' }],
  }
  expect(repaymentInput('de-DE', payment, [{ other: purchase, amount: '12,34' }], 'own')).toEqual(want)
  expect(repaymentInput('en-US', purchase, [{ other: payment, amount: '12.34' }], 'own')).toEqual(want)
})
it('keeps the private part out of a shared submission', () => {
  expect(
    repaymentInput(
      'en-US',
      payment,
      [
        { other: purchase, amount: '1' },
        { other: { ...purchase, space_id: 'shared' }, amount: '2' },
      ],
      'own',
    ),
  ).toBeNull()
})
