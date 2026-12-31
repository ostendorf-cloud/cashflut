// SPDX-License-Identifier: Elastic-2.0

import { amountChange } from './overview'
import { barLengths } from './statistics'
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
