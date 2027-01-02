// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { calendarMonths, isCalendarMonth, monthDays, nextDay, spanOfDays } from '../app/utils/period'

describe('the days of a month', () => {
  it('ends on the last day, also in February', () => {
    expect(monthDays('2027-01')).toEqual({ from: '2027-01-01', to: '2027-01-31' })
    expect(monthDays('2028-02').to).toBe('2028-02-29')
    expect(monthDays('2026-12').to).toBe('2026-12-31')
  })

  it('crosses the end of a month and of a year', () => {
    expect(nextDay('2026-12-31')).toBe('2027-01-01')
    expect(nextDay('2027-02-28')).toBe('2027-03-01')
  })
})

describe('isCalendarMonth', () => {
  it('knows whether the name of the month says enough', () => {
    expect(isCalendarMonth({ month: '2027-01' })).toBe(true)
    expect(isCalendarMonth({ month: '2027-01', from: '2027-01-01', to: '2027-01-31' })).toBe(true)
    expect(isCalendarMonth({ month: '2027-01', from: '2026-12-28', to: '2027-01-27' })).toBe(false)
    expect(isCalendarMonth({ month: '2027-01', from: '2027-01-01', to: '2027-01-27' })).toBe(false)
  })
})

describe('calendarMonths', () => {
  it('takes the months of the first and the last day', () => {
    const one = { from: '2027-01', to: '2027-01' }
    expect(calendarMonths({ month: '2027-01' })).toEqual(one)
    expect(calendarMonths({ month: '2027-01', from: '2027-01-01', to: '2027-01-31' })).toEqual(one)
    expect(calendarMonths({ month: '2027-01', from: '2026-12-28', to: '2027-01-27' })).toEqual({
      from: '2026-12',
      to: '2027-01',
    })
    // The last calendar month before the first salary can run into the next month.
    expect(calendarMonths({ month: '2026-08', from: '2026-08-01', to: '2026-09-09' })).toEqual({
      from: '2026-08',
      to: '2026-09',
    })
  })
})

describe('spanOfDays', () => {
  const today = '2027-01-08'
  const cases = [
    ['de-DE', '2026-12-28', '2027-01-27', 'short', '28. Dez.', '27. Jan.'],
    ['de-DE', '2026-12-28', '2027-01-27', 'long', '28. Dezember', '27. Januar'],
    ['de-DE', '2027-01-01', '2027-01-31', 'long', '1.', '31. Januar'],
    ['en-US', '2026-12-28', '2027-01-27', 'short', 'Dec 28', 'Jan 27'],
    ['en-US', '2027-01-01', '2027-01-31', 'long', 'January 1', '31'],
    ['en-US', '2026-03-28', '2026-04-27', 'short', 'Mar 28', 'Apr 27, 2026'],
    ['en-US', '2026-04-02', '2026-04-27', 'short', 'Apr 2', '27, 2026'],
    ['de-DE', '2026-04-02', '2026-04-27', 'long', '2.', '27. April 2026'],
  ] as const
  it.each(cases)('writes %s %s to %s in the style %s', (locale, from, to, style, first, last) => {
    expect(spanOfDays(locale, from, to, style, today)).toEqual({ from: first, to: last })
  })
})
