// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { countState, defaultYear, fileSize, parseTaxYear, yearChoices, yearOfQuery } from '../app/utils/tax'

const year = (value: number) => ({ year: value, marks: 1, receipts: 0 })

describe('the year of a tax mark', () => {
  it('follows the booking date for an empty field', () => {
    expect(parseTaxYear('  ')).toBeNull()
    expect(parseTaxYear('2025')).toBe(2025)
    for (const text of ['25', '1989', '2101', '2025.5', 'last year']) {
      expect(parseTaxYear(text)).toBeUndefined()
    }
  })

  it('reads the year of the address', () => {
    expect(yearOfQuery('2024')).toBe(2024)
    for (const value of [undefined, '', '24', '2201', ['2024']]) expect(yearOfQuery(value)).toBeNull()
  })

  it('shows this year, or the newest with marks when this one has none', () => {
    expect(defaultYear([], 2026)).toBe(2026)
    expect(defaultYear([year(2024), year(2025)], 2026)).toBe(2025)
    expect(defaultYear([year(2026), year(2027)], 2026)).toBe(2026)
    expect(yearChoices([year(2024), year(2025)], 2023, 2026)).toEqual([2026, 2025, 2024, 2023])
  })
})

describe('the count before a deletion', () => {
  it('waits for the count and names only marks that exist', () => {
    expect(countState('pending', true, undefined)).toBe('loading')
    // A stored count is not confirmed while it is read again.
    expect(countState('success', true, { marks: 0 })).toBe('loading')
    expect(countState('error', false, undefined)).toBe('failed')
    expect(countState('success', false, { marks: 0 })).toBe('none')
    expect(countState('success', false, { marks: 2 })).toBe('some')
  })
})

describe('the size of a receipt', () => {
  it('is never zero', () => {
    expect(fileSize('en-US', 1)).toBe('1 kB')
    expect(fileSize('en-US', 1536 * 1024)).toBe('1.5 MB')
    expect(fileSize('de-DE', 1536 * 1024)).toBe('1,5 MB')
  })
})
