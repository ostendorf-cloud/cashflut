// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import {
  emptyInterestForm,
  endedTermWithoutNext,
  hasNonZeroAmount,
  interestFormFromSuggestion,
  interestFormFromTerm,
  interestInput,
  parseEnteredRate,
  rateInput,
  taxInput,
} from '../app/utils/interest'

describe('parseEnteredRate', () => {
  it.each([
    ['en-US', '2', '2'],
    ['en-US', '2.375', '2.375'],
    ['en-US', '-0.5', '-0.5'],
    ['de-DE', '2,5', '2.5'],
    ['de-DE', '3,125 %', '3.125'],
    ['de-DE', '-0,5', '-0.5'],
    ['en-US', '0', '0'],
  ])('reads %s %s as %s', (locale, input, want) => {
    expect(parseEnteredRate(locale, input)).toBe(want)
  })

  it.each(['', 'abc', '100', '-100', '2.12345'])('refuses %s', (input) => {
    expect(parseEnteredRate('en-US', input)).toBeNull()
  })

  it('formats stored rates for editing', () => {
    expect(rateInput('de-DE', '2.375')).toBe('2,375')
    expect(rateInput('en-US', '2')).toBe('2')
  })
})

describe('interestInput', () => {
  it('validates a savings term with offer end, limit and base rate', () => {
    const form = {
      ...emptyInterestForm('savings', '2027-01-01'),
      rate: '3,5',
      ends_on: '2027-06-30',
      amount_limit: '50.000',
      base_rate: '1,25',
    }
    expect(interestInput('de-DE', 'savings', form)).toEqual({
      input: {
        valid_from: '2027-01-01',
        rate: '3.5',
        payout: 'monthly',
        ends_on: '2027-06-30',
        amount_limit: '50000',
        base_rate: '1.25',
      },
      errors: {},
    })
  })

  it('requires ends_on after start for a fixed-term deposit', () => {
    const form = {
      ...emptyInterestForm('fixed_term', '2027-01-01'),
      rate: '3',
      ends_on: '2027-01-01',
    }
    const result = interestInput('en-US', 'fixed_term', form)
    expect(result.input).toBeNull()
    expect(result.errors.ends_on).toBe('interest.error.depositEnd')
  })

  it('fills from term and suggestion', () => {
    const fromTerm = interestFormFromTerm('de-DE', {
      id: '1',
      valid_from: '2027-01-01',
      rate: '2.5',
      payout: 'quarterly',
      ends_on: null,
      amount_limit: '50000',
      base_rate: '1',
    })
    expect(fromTerm).toEqual({
      valid_from: '2027-01-01',
      rate: '2,5',
      payout: 'quarterly',
      ends_on: '',
      amount_limit: '50000',
      base_rate: '1',
    })
    const fromSug = interestFormFromSuggestion('en-US', {
      rate: '2',
      payout: 'monthly',
      valid_from: '2027-01-01',
      payments: 3,
    })
    expect(fromSug.rate).toBe('2')
    expect(fromSug.payout).toBe('monthly')
  })
})

describe('endedTermWithoutNext and hasNonZeroAmount', () => {
  it('detects ended deposits and offers without a follow-up term', () => {
    const dep = {
      id: '1',
      valid_from: '2026-01-01',
      rate: '3',
      payout: 'at_end' as const,
      ends_on: '2026-06-01',
      amount_limit: null,
      base_rate: null,
    }
    expect(endedTermWithoutNext('fixed_term', [dep], '2026-06-01')).toEqual(dep)
    expect(endedTermWithoutNext('fixed_term', [dep], '2026-05-31')).toBeNull()
    const offer = { ...dep, payout: 'monthly' as const }
    expect(endedTermWithoutNext('savings', [offer], '2026-06-01')).toBeNull()
    expect(endedTermWithoutNext('savings', [offer], '2026-06-02')).toEqual(offer)
  })

  it('recognizes non-zero decimal amounts', () => {
    expect(hasNonZeroAmount(['0.00', '0'])).toBe(false)
    expect(hasNonZeroAmount(['0.00', '16.99'])).toBe(true)
    expect(hasNonZeroAmount(['-4.25'])).toBe(true)
  })
})

describe('taxInput', () => {
  it.each([
    ['de-DE', '26,375', '1.000,00', '12,34'],
    ['en-US', '26.375', '1,000.00', '12.34'],
  ])('reads exact percentages and cents in %s', (locale, rate, annual, left) => {
    const form = {
      enabled: true,
      rate,
      annual_allowance: annual,
      remaining_allowance: left,
      remaining_year: 2026,
    }
    expect(taxInput(locale, form)).toEqual({
      ...form,
      rate: '26.375',
      annual_allowance: '1000.00',
      remaining_allowance: '12.34',
    })
    expect(taxInput(locale, { ...form, remaining_allowance: '1001' })).toBeNull()
    expect(taxInput(locale, { ...form, rate: '101' })).toBeNull()
  })
})
