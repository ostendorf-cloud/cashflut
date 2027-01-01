// SPDX-License-Identifier: Elastic-2.0

import { readdirSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { describe, expect, it } from 'vitest'
import type { Category, Transaction } from '@cashflut/api-client'
import de from '../i18n/locales/de-DE.json'
import en from '../i18n/locales/en-US.json'
import {
  categoryLabel,
  categoryNameKey,
  categoryOptions,
  draftRule,
  starterRules,
  sortingBadge,
} from '../app/utils/category'
import { emptyRule, ruleInput } from '../app/utils/rule'

const t = (key: string) => key

function category(id: string, key: string | null, rest: Partial<Category> = {}): Category {
  return { id, space_id: 'space', parent_id: null, key, name: null, kind: 'spending', ...rest }
}

// The starting set as the migrations create it.
function startingKeys(): string[] {
  const folder = fileURLToPath(new URL('../../../internal/db/migrations/', import.meta.url))
  return readdirSync(folder).flatMap((file) =>
    [...readFileSync(folder + file, 'utf8').matchAll(/\(\d+, '([a-z_.]+)', '[^']+'(?:, '[^']+')?\)/g)].map(
      (match) => match[1]!,
    ),
  )
}

describe('the names of categories', () => {
  it('has a name in both languages for every key of the starting set', () => {
    const keys = startingKeys()
    expect(keys.length).toBeGreaterThan(30)
    for (const messages of [en, de]) {
      const names: Record<string, string> = messages.categoryName
      for (const key of keys) {
        expect(names[categoryNameKey(key).replace('categoryName.', '')], key).toBeTruthy()
      }
    }
  })

  it('takes the own name, else the translated key, else Unsorted', () => {
    expect(categoryLabel(t, category('a', 'living.groceries', { name: 'Food' }))).toBe('Food')
    expect(categoryLabel(t, category('a', 'living.groceries'))).toBe('categoryName.living_groceries')
    expect(categoryLabel(t, undefined)).toBe('category.unsorted')
    const transfers = category('a', 'transfers')
    expect(categoryLabel(t, transfers, 'other')).toBe('categoryName.transfers')
    expect(categoryLabel(t, transfers, 'space')).toBe('categoryName.transfers_household')
  })

  it('lists the options in two levels', () => {
    const list = [
      category('1', null, { name: 'Living' }),
      category('2', null, { name: 'Health' }),
      category('3', null, { name: 'Food', parent_id: '1' }),
    ]
    expect(categoryOptions(list, (c) => c.name!)).toEqual([
      { value: '1', label: 'Living' },
      { value: '3', label: 'Living › Food' },
      { value: '2', label: 'Health' },
    ])
  })
})

describe('a rule', () => {
  const transaction = {
    counterparty_iban: 'DE1',
    counterparty_name: 'Shop',
    purpose: 'Card',
    amount: '-1.00',
  } as Transaction

  it('starts from the IBAN, else the name, else the purpose, else the title', () => {
    const direction = 'cost'
    expect(draftRule(transaction, 'Shop')).toEqual({ direction, counterparty_iban: 'DE1' })
    expect(draftRule({ ...transaction, counterparty_iban: '' }, 'Shop')).toEqual({
      direction,
      counterparty: 'Shop',
    })
    const unnamed = { ...transaction, counterparty_iban: '', counterparty_name: '' }
    const blank = { ...unnamed, counterparty_name: '  ', purpose: ' Card ' }
    expect(draftRule(blank, 'Card')).toEqual({ direction, purpose: 'Card' })
    expect(draftRule({ ...blank, purpose: ' ' }, ' Bank note ')).toEqual({
      direction,
      counterparty: 'Bank note',
    })
    expect(draftRule(unnamed, 'Card')).toEqual({ direction, purpose: 'Card' })
    expect(draftRule({ ...unnamed, purpose: ' ' }, 'Zinsen')).toEqual({ direction, counterparty: 'Zinsen' })
  })

  it.each([
    ['-0.01', 'cost'],
    ['900000000000000.0001', 'income'],
    ['0.0000', 'both'],
    ['-0.00', 'both'],
  ])('takes the direction of a transaction of %s', (amount, direction) => {
    expect(draftRule({ ...transaction, amount }, 'Shop')).toMatchObject({ direction })
  })

  it('reads a comma as a decimal point and cleans the IBAN', () => {
    const { input } = ruleInput({
      ...emptyRule,
      category_id: 'c',
      counterparty_iban: 'de02 1203',
      amount_min: '9,50',
      amount_max: '10',
      direction: 'income',
    })
    expect(input).toMatchObject({
      direction: 'income',
      counterparty_iban: 'DE021203',
      amount_min: '9.50',
      priority: 100,
    })
    expect(input?.purpose).toBeNull()
  })

  it('names what is wrong', () => {
    expect(Object.keys(ruleInput(emptyRule).errors).sort()).toEqual(['category_id', 'conditions'])
    const { input, errors } = ruleInput({
      ...emptyRule,
      category_id: 'c',
      priority: '1001',
      counterparty_iban: 'DE-1',
      amount_min: '1.00001',
      merchant_category_code: '54',
    })
    expect(input).toBeUndefined()
    expect(Object.keys(errors).sort()).toEqual([
      'amount_min',
      'counterparty_iban',
      'merchant_category_code',
      'priority',
    ])
    // Compared exactly, beyond what a float holds.
    const range = { amount_min: '900000000000000.0002', amount_max: '900000000000000.0001' }
    expect(ruleInput({ ...emptyRule, category_id: 'c', ...range }).errors).toHaveProperty('amount_max')
  })
})

describe('starter rules', () => {
  const names = (key: string) =>
    [en, de].map((messages) => messages.categoryName[key.slice(13) as keyof typeof en.categoryName])
  it('resolves a unique custom target in either language', () => {
    const parent = category('p', null, { name: ' Digitales ' })
    const child = category('c', null, { name: 'AI services', parent_id: 'p' })
    const rows = [parent, child, category('x', null, { name: 'KI-Dienste', kind: 'income' })]
    expect(starterRules(rows, t, names)).toEqual([
      { category_id: 'c', purpose: 'starter.examples.digital_ai_services' },
    ])
    expect(starterRules([...rows, { ...child, id: 'other' }], t, names)).toEqual([])
    expect(
      starterRules(
        [...rows, category('k', 'digital.ai_services', { parent_id: 'p', name: 'Custom' })],
        t,
        names,
      )[0]?.category_id,
    ).toBe('k')
  })
  it.each([
    ['renamed', [category('p', null, { name: 'Tech' })]],
    ['ambiguous', [category('p', null, { name: 'Digital' }), category('q', null, { name: 'Digitales' })]],
  ] as const)('uses keyed children when the custom parent is %s', (_, parents) => {
    const rows = [
      ...parents,
      category('apps', 'digital.apps_and_software', { parent_id: 'p' }),
      category('ai', 'digital.ai_services', { parent_id: 'p' }),
    ]
    expect(starterRules(rows, t, names)).toEqual([
      { category_id: 'apps', purpose: 'starter.examples.digital_apps_and_software' },
      { category_id: 'ai', purpose: 'starter.examples.digital_ai_services' },
    ])
  })
  it('offers ten editable conditions', () => {
    const rows = Array.from(new Set(startingKeys())).map((key) =>
      category(key, key, { parent_id: key.includes('.') ? key.split('.')[0]! : null }),
    )
    const drafts = starterRules(rows, t, names)
    expect(drafts).toHaveLength(10)
    for (const draft of drafts) {
      expect(ruleInput({ ...emptyRule, ...draft }).input).toBeTruthy()
    }
  })
  it('keeps the previous label only in a conflicting locale and area', () => {
    const gifts = category('g', 'gifts')
    const other = category('o', null, { name: ' GIFTs ' })
    const translate = (key: string) => (key === 'categoryName.gifts' ? 'Gifts' : key)
    expect(categoryLabel(translate, gifts, undefined, [other])).toBe('categoryReview.oldGifts')
    expect(categoryLabel(translate, gifts, undefined, [{ ...other, space_id: 'other' }])).toBe('Gifts')
    expect(categoryLabel(() => 'Geschenke', gifts, undefined, [other])).toBe('Geschenke')
  })
})

it('counts open payments only once across areas', () => {
  const personal = { unsorted: 2, suggested: 3, recent: 4, proposals: 1 }
  const shared = { unsorted: 1, suggested: 0, recent: 1, proposals: 2 }
  expect(sortingBadge(personal, shared)).toBe(6)
  expect(sortingBadge(personal, undefined)).toBe(5)
})
