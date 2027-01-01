// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { householdSettlements } from '../app/utils/report'

describe('household settlements', () => {
  const alex = { name: 'Alex', difference: '64.22' }
  const sam = { name: 'Sam', difference: '-64.22' }
  const settlement = { from: 'Sam', to: 'Alex', amount: '64.22' }

  it('names the payer and recipient when two people balance', () => {
    expect(householdSettlements([alex, sam])).toEqual([settlement])
  })

  it.each(['0.00', '-0.00'])('ignores a third person with a difference of %s', (difference) => {
    expect(householdSettlements([{ name: 'Kim', difference }, alex, sam])).toEqual([settlement])
  })

  it('gives each payer one line when three people balance with one recipient', () => {
    expect(
      householdSettlements([
        { name: 'Sam', difference: '-40.11' },
        alex,
        { name: 'Kim', difference: '-24.110' },
      ]),
    ).toEqual([
      { from: 'Sam', to: 'Alex', amount: '40.11' },
      { from: 'Kim', to: 'Alex', amount: '24.110' },
    ])
  })

  it('leaves settlement to the household when a payer would need to split a payment', () => {
    expect(
      householdSettlements([
        sam,
        { name: 'Alex', difference: '40.11' },
        { name: 'Kim', difference: '24.11' },
      ]),
    ).toEqual([])
  })

  it('leaves settlement to the household when differences do not balance', () => {
    expect(householdSettlements([alex, { name: 'Sam', difference: '-64.21' }])).toEqual([])
  })
})
