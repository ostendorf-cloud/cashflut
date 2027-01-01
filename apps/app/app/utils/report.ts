// SPDX-License-Identifier: Elastic-2.0

import { amountChange } from './overview'
import { barLengths } from './statistics'
import { isNegative, sameAmount } from './amount'
const tones = ['blue', 'violet', 'amber', 'teal', 'indigo', 'slate'] as const
export type ReportTone = (typeof tones)[number]

export type ReportColor = ReportTone | 'green' | 'red'

export function reportColor(tone: ReportColor, fill = false) {
  if (tone === 'red') return 'var(--destructive)'
  if (tone === 'indigo') return 'color-mix(in oklab, var(--mark-indigo) 60%, var(--foreground))'
  return 'var(--category-' + tone + (fill ? '-fill)' : ')')
}

export function reportTone(id: string): ReportTone {
  return tones[parseInt(id.slice(-6), 16) % tones.length]!
}

export function contributionLengths(rows: { currency: string; paid: string }[]) {
  const lengths: number[] = []
  for (const currency of new Set(rows.map((row) => row.currency))) {
    const indices = rows.flatMap((row, index) => (row.currency === currency ? [index] : []))
    barLengths(indices.map((index) => rows[index]!.paid)).forEach((length, i) => {
      lengths[indices[i]!] = length
    })
  }
  return lengths
}

export function reportSum(...values: string[]) {
  return values.reduce((sum, value) => amountChange(sum, opposite(value)), '0')
}
export function opposite(amount: string) {
  return amount.startsWith('-') ? amount.slice(1) : '-' + amount
}

export function householdSettlements(rows: { name?: string; difference?: string }[]) {
  const payers: { name: string; amount: string }[] = []
  let recipient: { name: string; amount: string } | undefined

  for (const { name, difference } of rows) {
    if (!difference) return []
    if (sameAmount(difference, '0') || sameAmount(difference, '-0')) continue
    if (!name) return []

    if (isNegative(difference)) {
      payers.push({ name, amount: opposite(difference) })
    } else {
      if (recipient) return []
      recipient = { name, amount: difference }
    }
  }

  if (!recipient || !sameAmount(reportSum(...payers.map(({ amount }) => amount)), recipient.amount)) return []

  const to = recipient.name
  return payers.map(({ name, amount }) => ({ from: name, to, amount }))
}
