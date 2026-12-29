// SPDX-License-Identifier: Elastic-2.0
import type { Transaction } from '@cashflut/api-client'
import { isNegative, parseEnteredAmount } from './amount'

type Booking = Pick<Transaction, 'id' | 'amount' | 'space_id' | 'currency'>
export function repaymentInput(
  locale: string,
  booking: Booking,
  rows: { other: Booking; amount: string }[],
  personal: string,
) {
  const purchase = isNegative(booking.amount)
  if (!rows.length || rows.length > 50 || (purchase && rows.length !== 1)) return null
  const parts = []
  const payment = purchase ? rows[0]!.other : booking
  let area = payment.space_id
  for (const { other, amount } of rows) {
    const value = parseEnteredAmount(locale, amount)
    if (
      !value ||
      !/[1-9]/.test(value) ||
      other.currency !== booking.currency ||
      purchase === isNegative(other.amount)
    )
      return null
    const space = other.space_id === booking.space_id ? booking.space_id : personal
    if (parts.length && area !== space) return null
    area = space
    parts.push({ purchase_id: purchase ? booking.id : other.id, amount: value })
  }
  return { payment_id: payment.id, space_id: area, parts }
}
