// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  sameSplit,
  completeSplit,
  equalShares,
  splitShares,
  checkShares,
  parsePercent,
  percentString,
} from '../app/utils/shares'

describe('parsePercent', () => {
  it.each([
    ['', 0],
    ['0', 0],
    ['50', 5000],
    ['33.3', 3330],
    ['33,33', 3333],
    [' 100.00 ', 10_000],
  ])('reads %j', (input, value) => {
    expect(parsePercent(input)).toBe(value)
  })

  it.each(['101', '100.01', '-1', '1.234', 'a', '.5', '1e2'])('refuses %j', (input) => {
    expect(parsePercent(input)).toBeNull()
  })
})

describe('percentString', () => {
  it('writes the decimal string of the contract', () => {
    expect([0, 5000, 3330, 3333, 5, 10_000].map(percentString)).toEqual([
      '0',
      '50',
      '33.3',
      '33.33',
      '0.05',
      '100',
    ])
  })
})

describe('checkShares', () => {
  it('counts three thirds as exactly 100', () => {
    const check = checkShares({ a: '33.33', b: '33.33', c: '33.34' })
    expect(check).toMatchObject({ total: 10_000, exceeds: false, invalid: [] })
    expect(check.shares).toHaveLength(3)
  })

  it('refuses more than 100 percent', () => {
    expect(checkShares({ a: '60', b: '40.01' })).toMatchObject({ exceeds: true, shares: null })
  })

  it('names the fields that hold no share', () => {
    expect(checkShares({ a: 'x', b: '10' })).toMatchObject({ invalid: ['a'], shares: null })
  })
})

it('checks the combined percentages before separating household entries', () => {
  const valid = checkShares({ member: '60', 'person:other': '40' })
  expect(splitShares(valid.shares!)).toEqual({
    shares: [{ user_id: 'member', percent: '60' }],
    person_shares: [{ person_id: 'other', percent: '40' }],
  })
  expect(checkShares({ member: '60.01', 'person:other': '40' }).shares).toBeNull()
})

it('distributes hundredths and requires complete allocations only in the batch editor', () => {
  const thirds = equalShares(['a', 'b', 'person:c'])
  expect(thirds).toEqual({ a: '33.34', b: '33.33', 'person:c': '33.33' })
  expect(completeSplit(thirds)?.person_shares).toEqual([{ person_id: 'c', percent: '33.33' }])
  expect(completeSplit({ a: '100', b: '0' })?.shares).toHaveLength(2)
  expect(completeSplit({ a: '99.99' })).toBeNull()
  expect(completeSplit({ a: '100', b: '0.01' })).toBeNull()
  expect(sameSplit({ a: '60', b: '40' }, { a: '40', b: '60' })).toBe(false)
  expect(sameSplit({ a: '60.00' }, { a: '60' })).toBe(true)
})
