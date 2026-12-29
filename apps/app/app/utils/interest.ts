// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { formatDecimal, parseEnteredAmount } from './amount'
import { messageKey } from './message-key'

export type InterestKind = Schemas['InterestKind']
export type InterestPayout = Schemas['InterestPayout']

export interface InterestForm {
  valid_from: string
  rate: string
  payout: InterestPayout
  ends_on: string
  amount_limit: string
  base_rate: string
}

export type InterestErrors = Partial<Record<keyof InterestForm, string>>

const ratePattern = /^-?[0-9]{1,2}(\.[0-9]{1,4})?$/
const dayPattern = /^\d{4}-\d{2}-\d{2}$/

/**
 * Reads an interest rate such as `2,5`, `-0,5` or `2.375` into the decimal string of the API, or
 * null when outside `-99.9999` to `99.9999`.
 */
export function parseEnteredRate(locale: string, input: string): string | null {
  const cleaned = input.replace(/%/g, '').trim()
  if (!cleaned) return null
  const parsed = parseEnteredAmount(locale, cleaned, { negative: true })
  if (parsed === null || !ratePattern.test(parsed)) return null
  return parsed
}

/** Formats a stored rate for editing in the active locale. */
export function rateInput(locale: string, value: string): string {
  return formatDecimal(locale, value)
}

/** Formats a stored amount limit for editing in the active locale. */
export function limitInput(locale: string, value: string): string {
  return formatDecimal(locale, value)
}

export function emptyInterestForm(kind: InterestKind, startDay: string): InterestForm {
  return {
    valid_from: startDay,
    rate: '',
    payout: kind === 'savings' ? 'monthly' : 'at_end',
    ends_on: '',
    amount_limit: '',
    base_rate: '',
  }
}

export function interestFormFromTerm(locale: string, term: Schemas['InterestTerm']): InterestForm {
  return {
    valid_from: term.valid_from,
    rate: rateInput(locale, term.rate),
    payout: term.payout,
    ends_on: term.ends_on ?? '',
    amount_limit: term.amount_limit ? limitInput(locale, term.amount_limit) : '',
    base_rate: term.base_rate ? rateInput(locale, term.base_rate) : '',
  }
}

export function interestFormFromSuggestion(
  locale: string,
  suggestion: Schemas['InterestSuggestion'],
): InterestForm {
  return {
    valid_from: suggestion.valid_from,
    rate: rateInput(locale, suggestion.rate),
    payout: suggestion.payout,
    ends_on: '',
    amount_limit: '',
    base_rate: '',
  }
}

function validDay(value: string): boolean {
  if (!dayPattern.test(value)) return false
  const year = Number(value.slice(0, 4))
  return year >= 1900 && year <= 2200
}

export function interestInput(
  locale: string,
  kind: InterestKind,
  form: InterestForm,
): { input: Schemas['InterestTermInput'] | null; errors: InterestErrors } {
  const errors: InterestErrors = {}
  const validFrom = form.valid_from.trim()
  if (!validDay(validFrom)) errors.valid_from = messageKey('interest.error.validFrom')

  const rate = parseEnteredRate(locale, form.rate)
  if (rate === null) errors.rate = messageKey('interest.error.rate')

  const endsOn = form.ends_on.trim()
  if (kind === 'fixed_term') {
    if (!validDay(endsOn) || (validDay(validFrom) && endsOn <= validFrom)) {
      errors.ends_on = messageKey('interest.error.depositEnd')
    }
  } else if (endsOn) {
    if (!validDay(endsOn) || (validDay(validFrom) && endsOn < validFrom)) {
      errors.ends_on = messageKey('interest.error.offerEnd')
    }
  }

  let amountLimit: string | null = null
  const rawLimit = form.amount_limit.trim()
  if (kind === 'savings' && rawLimit) {
    const parsed = parseEnteredAmount(locale, rawLimit)
    if (parsed === null || !/[1-9]/.test(parsed)) {
      errors.amount_limit = messageKey('interest.error.amountLimit')
    } else {
      amountLimit = parsed
    }
  }

  let baseRate: string | null = null
  const rawBase = form.base_rate.trim()
  if (kind === 'savings' && rawBase && (endsOn || rawLimit)) {
    const parsed = parseEnteredRate(locale, rawBase)
    if (parsed === null) errors.base_rate = messageKey('interest.error.rate')
    else baseRate = parsed
  }

  if (Object.keys(errors).length > 0 || rate === null) return { input: null, errors }
  return {
    input: {
      valid_from: validFrom,
      rate,
      payout: form.payout,
      ends_on: endsOn || null,
      amount_limit: kind === 'savings' ? amountLimit : null,
      base_rate: kind === 'savings' && (endsOn || amountLimit) ? baseRate : null,
    },
    errors,
  }
}

/**
 * Returns the newest term when it is an ended fixed-term deposit or savings offer with no later
 * term entered. Terms are ordered newest first.
 */
export function endedTermWithoutNext(
  kind: InterestKind,
  terms: Schemas['InterestTerm'][],
  todayDay: string,
): Schemas['InterestTerm'] | null {
  const newest = terms[0]
  if (!newest || !newest.ends_on || newest.valid_from > todayDay) return null
  const ended = kind === 'fixed_term' ? newest.ends_on <= todayDay : newest.ends_on < todayDay
  return ended ? newest : null
}

/** True when at least one decimal string in the list is non-zero. */
export function hasNonZeroAmount(values: string[]): boolean {
  return values.some((value) => /[1-9]/.test(value))
}

export function payoutKey(payout: InterestPayout): string {
  return {
    monthly: messageKey('interest.payout.monthly'),
    quarterly: messageKey('interest.payout.quarterly'),
    yearly: messageKey('interest.payout.yearly'),
    at_end: messageKey('interest.payout.atEnd'),
  }[payout]
}

/** Parse localized values and compare cents without a floating point conversion. */
export function taxInput(
  locale: string,
  form: Schemas['InterestTaxSettings'],
): Schemas['InterestTaxSettings'] | null {
  const rate = parseEnteredAmount(locale, form.rate)
  const annual = parseEnteredAmount(locale, form.annual_allowance, { wholeDigits: 17 })
  const left = parseEnteredAmount(locale, form.remaining_allowance, { wholeDigits: 17 })
  if (!rate || !annual || !left || !/^(?:\d{1,2}(?:\.\d{1,4})?|100(?:\.0{1,4})?)$/.test(rate)) return null
  const cents = (value: string) => {
    const [whole, fraction = ''] = value.split('.')
    return BigInt(whole + fraction.padEnd(2, '0'))
  }
  if (/\.\d{3}/.test(annual) || /\.\d{3}/.test(left) || cents(left) > cents(annual)) return null
  return { ...form, rate, annual_allowance: annual, remaining_allowance: left }
}
