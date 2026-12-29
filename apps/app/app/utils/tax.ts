// SPDX-License-Identifier: Elastic-2.0

import type { TaxMark, TaxYear } from '@cashflut/api-client'
import type { Titled } from './title'

/** The marks and receipts that go with one deletion. Empty means the own Cashflut account. */
export interface TaxCountTarget {
  account_id?: string
  import_id?: string
  transaction_id?: string
}

/** The transaction whose tax mark the dialog shows, and the mark when there is one. */
export interface TaxMarkTarget {
  transactionId: string
  markId: string | null
  transaction: Titled
  bookingDate: string
  amount: string
  currency: string
}

export function taxTargetOf(
  row: {
    id: string
    tax_mark_id?: string | null
    booking_date: string
    currency: string
  } & Titled,
): TaxMarkTarget {
  return {
    transactionId: row.id,
    markId: row.tax_mark_id ?? null,
    transaction: row,
    bookingDate: row.booking_date,
    amount: row.amount,
    currency: row.currency,
  }
}

export function taxTargetOfMark(mark: TaxMark): TaxMarkTarget {
  return {
    transactionId: mark.transaction_id,
    markId: mark.id,
    transaction: mark,
    bookingDate: mark.booking_date,
    amount: mark.amount,
    currency: mark.currency,
  }
}

export type CountState = 'loading' | 'failed' | 'none' | 'some'

export function countState(
  status: 'pending' | 'success' | 'error',
  loading: boolean,
  count: number | undefined,
): CountState {
  if (loading || status === 'pending') return 'loading'
  if (status === 'error' || count === undefined) return 'failed'
  return count > 0 ? 'some' : 'none'
}

/**
 * The year a field holds: null for an empty field, which follows the booking date, and undefined for
 * what is no year the API takes.
 */
export function parseTaxYear(text: string): number | null | undefined {
  const value = text.trim()
  if (value === '') return null
  if (!/^\d{4}$/.test(value)) return undefined
  const year = Number(value)
  return year >= 1990 && year <= 2100 ? year : undefined
}

/** The year the address names, or null when it names none. */
export function yearOfQuery(value: unknown): number | null {
  if (typeof value !== 'string' || !/^\d{4}$/.test(value)) return null
  const year = Number(value)
  return year >= 1900 && year <= 2200 ? year : null
}

/** The year the page shows without one in the address: this one, unless only others have marks. */
export function defaultYear(years: TaxYear[], current: number): number {
  if (years.length === 0 || years.some((item) => item.year === current)) return current
  return Math.max(...years.map((item) => item.year))
}

/** The years to choose from, the newest first: those with marks, this one and the shown one. */
export function yearChoices(years: TaxYear[], shown: number, current: number): number[] {
  return [...new Set([...years.map((item) => item.year), shown, current])].sort((a, b) => b - a)
}

export const maxReceipts = 20

type PurchaseShare = Pick<TaxMark, 'personal' | 'repaid' | 'remaining'>
export function hasPurchaseShare(mark: PurchaseShare): mark is Required<PurchaseShare> {
  return mark.personal !== undefined && mark.repaid !== undefined && mark.remaining !== undefined
}
