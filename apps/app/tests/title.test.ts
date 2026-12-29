// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import de from '../i18n/locales/de-DE.json'
import en from '../i18n/locales/en-US.json'
import { purposeBelow, transactionTitle, type Titled } from '../app/utils/title'

const item = (rest: Partial<Titled>): Titled => ({
  counterparty_name: '',
  purpose: '',
  amount: '-1',
  ...rest,
})

describe.each([
  ['en-US', en.transactionTitle, 'Interest', 'Expense', 'Income'],
  ['de-DE', de.transactionTitle, 'Zinsen', 'Ausgabe', 'Einnahme'],
])('the title of a transaction in %s', (_, labels, interest, expense, income) => {
  const title = (rest: Partial<Titled>) => transactionTitle(item(rest), (key) => labels[key])

  it('takes the text of the API, else the label of its key', () => {
    expect(title({ title: 'Shop', counterparty_name: 'Other' })).toBe('Shop')
    expect(title({ title_key: 'interest' })).toBe(interest)
  })

  it('names an answer from before the titles', () => {
    expect(title({ counterparty_name: ' Shop ', purpose: 'Bread' })).toBe('Shop')
    expect(title({ counterparty_name: ' ', purpose: 'Bread' })).toBe('Bread')
    expect(title({ purpose: null })).toBe(expense)
    expect(title({ amount: '1' })).toBe(income)
  })
})

it('does not repeat a purpose that is the title', () => {
  expect(purposeBelow(item({ purpose: ' Bread ' }), 'Bread')).toBe('')
  expect(purposeBelow(item({ purpose: 'Bread' }), 'Shop')).toBe('Bread')
  expect(purposeBelow(item({ purpose: null }), 'Shop')).toBe('')
})
