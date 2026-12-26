// SPDX-License-Identifier: Elastic-2.0

import type { TaxMark, TaxYear } from '@cashflut/api-client'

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
  counterparty: string
  bookingDate: string
  amount: string
  currency: string
}

export function taxTargetOf(row: {
  id: string
  tax_mark_id?: string | null
  counterparty_name: string
  booking_date: string
  amount: string
  currency: string
}): TaxMarkTarget {
  return {
    transactionId: row.id,
    markId: row.tax_mark_id ?? null,
    counterparty: row.counterparty_name,
    bookingDate: row.booking_date,
    amount: row.amount,
    currency: row.currency,
  }
}

export function taxTargetOfMark(mark: TaxMark): TaxMarkTarget {
  return {
    transactionId: mark.transaction_id,
    markId: mark.id,
    counterparty: mark.counterparty_name,
    bookingDate: mark.booking_date,
    amount: mark.amount,
    currency: mark.currency,
  }
}

export type CountState = 'loading' | 'failed' | 'none' | 'some'

export function countState(
  status: 'pending' | 'success' | 'error',
  loading: boolean,
  count: { marks: number } | undefined,
): CountState {
  if (loading || status === 'pending') return 'loading'
  if (status === 'error' || !count) return 'failed'
  return count.marks > 0 ? 'some' : 'none'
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
export const maxReceiptBytes = 10 * 1024 * 1024
export const receiptTypes = '.pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png'

/** The size of a file in KB or MB, rounded up so that no file has the size zero. */
export function fileSize(locale: string, bytes: number): string {
  const megabytes = bytes >= 1024 * 1024
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: megabytes ? 'megabyte' : 'kilobyte',
    maximumFractionDigits: megabytes ? 1 : 0,
  }).format(megabytes ? bytes / (1024 * 1024) : Math.max(1, Math.ceil(bytes / 1024)))
}
