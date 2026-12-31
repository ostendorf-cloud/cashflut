// SPDX-License-Identifier: Elastic-2.0

/** Use one integer scale even when a currency carries fractions of a cent. */
export function units(values: string[]) {
  const scale = Math.max(...values.map((v) => v.split('.')[1]?.length ?? 0))
  const amounts = values.map((value) => {
    const [whole, fraction = ''] = value.split('.')
    return BigInt(whole + fraction.padEnd(scale, '0'))
  })
  return { amounts, scale }
}

export function amountChange(current: string, previous: string): string {
  const { amounts, scale } = units([current, previous])
  const change = amounts[0]! - amounts[1]!
  if (!scale) return change.toString()
  const digits = (change < 0n ? -change : change).toString().padStart(scale + 1, '0')
  return (change < 0n ? '-' : '') + digits.slice(0, -scale) + '.' + digits.slice(-scale)
}

/** A negative part cannot be drawn as a share of income. Keep the signed numbers alone. */
export function monthlyParts(...values: string[]): number[] {
  const { amounts } = units(values)
  const total = amounts.reduce((sum, n) => sum + n, 0n)
  if (total <= 0n || amounts.some((n) => n < 0n)) return []
  return amounts.map((n) => Number((n * 10000n) / total) / 100)
}
