// SPDX-License-Identifier: Elastic-2.0
import { expect, it } from 'vitest'
import { amountChange, monthlyParts } from '../app/utils/overview'

it('retains the precision of both balances', () => {
  expect(amountChange('100000000000000.0001', '100000000000000.01')).toBe('-0.0099')
  expect(amountChange('-1', '-3')).toBe('2')
})
it('omits the income shares for withdrawals and overspending', () => {
  expect(monthlyParts('1948.40', '300', '716.60')).toEqual([65.71, 10.11, 24.16])
  expect(monthlyParts('1', '-1', '1')).toEqual([])
  expect(monthlyParts('2', '0', '-1')).toEqual([])
})
