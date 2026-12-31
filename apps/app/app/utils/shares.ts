// SPDX-License-Identifier: Elastic-2.0

// Shares of a household account. They are counted in whole hundredths of a percent, so that
// `33.33 + 33.33 + 33.34` is exactly 100.

const percent = /^(100(\.0{1,2})?|\d{1,2}(\.\d{1,2})?)$/

/** The whole of an account, in hundredths of a percent. */
export const whole = 10_000

/**
 * Reads what a person typed, with a comma or a dot, into hundredths of a percent. An empty field
 * counts 0. Null means that the text is no share.
 */
export function parsePercent(input: string): number | null {
  const text = input.trim().replace(',', '.')
  if (text === '') return 0
  if (!percent.test(text)) return null
  const [units = '0', fraction = ''] = text.split('.')
  return Number(units) * 100 + Number(fraction.padEnd(2, '0'))
}

/** Hundredths of a percent as the decimal string of the contract. */
export function percentString(hundredths: number): string {
  const units = Math.trunc(hundredths / 100)
  const rest = hundredths % 100
  if (rest === 0) return String(units)
  return `${units}.${String(rest).padStart(2, '0')}`.replace(/0$/, '')
}

export function isZeroPercent(value: string): boolean {
  return parsePercent(value) === 0
}

export interface ShareCheck {
  /** The members whose field holds no share. */
  invalid: string[]
  /** The sum of the readable fields, in hundredths. */
  total: number
  /** True when the sum is more than 100 percent. */
  exceeds: boolean
  /** The shares to send, or null when a field is wrong or the sum is too high. */
  shares: { user_id: string; percent: string }[] | null
}

export function checkShares(inputs: Record<string, string>): ShareCheck {
  const invalid: string[] = []
  const shares: { user_id: string; percent: string }[] = []
  let total = 0
  for (const [user_id, input] of Object.entries(inputs)) {
    const value = parsePercent(input)
    if (value === null) {
      invalid.push(user_id)
      continue
    }
    total += value
    shares.push({ user_id, percent: percentString(value) })
  }
  const exceeds = total > whole
  return { invalid, total, exceeds, shares: invalid.length === 0 && !exceeds ? shares : null }
}

/** Keep the two kinds of target distinct while validating their combined total. */
export function splitShares(rows: NonNullable<ShareCheck['shares']>) {
  return {
    shares: rows.filter((s) => !s.user_id.startsWith('person:')),
    person_shares: rows
      .filter((s) => s.user_id.startsWith('person:'))
      .map((s) => ({ person_id: s.user_id.slice(7), percent: s.percent })),
  }
}

export function contributionTarget(value: string) {
  if (!value) return {}
  return value.startsWith('person:') ? { person_id: value.slice(7) } : { user_id: value }
}

export function equalShares(ids: string[]) {
  return Object.fromEntries(
    ids.map((id, i) => [
      id,
      percentString(Math.floor(whole / ids.length) + (i < whole % ids.length ? 1 : 0)),
    ]),
  )
}

export function completeSplit(inputs: Record<string, string>) {
  const { shares, total } = checkShares(inputs)
  return total === whole && shares ? splitShares(shares) : null
}

export function sameSplit(left: Record<string, string>, right: Record<string, string>) {
  return (
    Object.keys(left).length === Object.keys(right).length &&
    Object.entries(left).every(
      ([id, value]) => right[id] !== undefined && parsePercent(value) === parsePercent(right[id]!),
    )
  )
}
