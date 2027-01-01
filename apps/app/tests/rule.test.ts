// SPDX-License-Identifier: Elastic-2.0

import type { CategoryRule, CategoryRulePreview } from '@cashflut/api-client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref } from 'vue'
import { useRulePreview } from '../app/composables/useRulePreview'
import { inDirection, ruleConditions, searchHit } from '../app/utils/rule'

type Input = Parameters<typeof useRulePreview>[0]
type Value = NonNullable<ReturnType<Input>>

const t = (key: string, named: Record<string, string>) =>
  [key.split('.').pop(), ...Object.values(named)].join(' ').replace(/\s/g, ' ')

describe('the conditions of a rule', () => {
  const rule = (values: Partial<CategoryRule>) => ruleConditions(values as CategoryRule, 'de-DE', t)

  it('lists each in short', () => {
    expect(
      rule({
        counterparty: 'Shop',
        counterparty_iban: 'DE00123412341234120000',
        purpose: 'Abo',
        merchant_category_code: '5541',
      }),
    ).toEqual(['counterparty Shop', 'iban DE00 … 0000', 'purpose Abo', 'code 5541 5541'])
  })

  it.each([
    ['500.0000', null, 'amountMin 500 €'],
    [null, '9.5000', 'amountMax 9,50 €'],
    ['5.0000', '20.0000', 'amountRange 5 20 €'],
  ])('writes the amounts %s and %s', (amount_min, amount_max, text) => {
    expect(rule({ amount_min, amount_max })).toEqual([text])
  })

  it('shows a merchant code without a known name as it is', () => {
    expect(rule({ merchant_category_code: '0001' })).toEqual(['code 0001'])
  })
})

it('finds a term in any text without regard to case', () => {
  expect(searchHit(['Living', null, 'Café MÜLLER'], ' müll ', 'de-DE')).toBe(true)
  expect(searchHit(['Living', undefined], 'shop', 'de-DE')).toBe(false)
  expect(searchHit(['Living'], '  ', 'de-DE')).toBe(true)
})

it('counts a rule for both directions in each of them', () => {
  const rules = [{ direction: 'both' }, {}, { direction: 'cost' }, { direction: 'income' }] as const
  const count = (direction: 'both' | 'cost' | 'income') =>
    rules.filter((r) => inDirection(r, direction)).length
  expect([count('both'), count('cost'), count('income')]).toEqual([4, 3, 3])
})

describe('the preview of a rule', () => {
  beforeEach(() => void vi.useFakeTimers())
  afterEach(() => void vi.useRealTimers())

  const answer = (matched: number, more: Partial<CategoryRulePreview> = {}) =>
    ({ matched, changed: 0, items: [], version: 'v1', ...more }) as CategoryRulePreview
  function setup(send: (input: Value) => Promise<CategoryRulePreview>) {
    const input = ref<Value | undefined>({ category_id: 'c', priority: 100, counterparty: 'A' })
    const scope = effectScope()
    const result = scope.run(() => useRulePreview(() => input.value, send))!
    return { input, scope, ...result }
  }

  it('asks once for several quick edits', async () => {
    const send = vi.fn(async () => answer(1))
    const { input, preview, loading } = setup(send)
    input.value = { category_id: 'c', priority: 100, counterparty: 'AB' }
    await vi.advanceTimersByTimeAsync(200)
    input.value = { category_id: 'c', priority: 100, counterparty: 'ABC' }
    await vi.advanceTimersByTimeAsync(299)
    expect(send).not.toHaveBeenCalled()
    expect(loading.value).toBe(true)
    await vi.advanceTimersByTimeAsync(1)
    expect(send).toHaveBeenCalledOnce()
    expect(send).toHaveBeenCalledWith({ category_id: 'c', priority: 100, counterparty: 'ABC', limit: 3 })
    expect(preview.value?.matched).toBe(1)
    expect(loading.value).toBe(false)
  })

  it('ignores an answer that arrives after a later one', async () => {
    const resolve: ((value: CategoryRulePreview) => void)[] = []
    const { input, preview } = setup(() => new Promise((done) => resolve.push(done)))
    await vi.advanceTimersByTimeAsync(300)
    input.value = { category_id: 'c', priority: 100, counterparty: 'B' }
    await vi.advanceTimersByTimeAsync(300)
    resolve[1]!(answer(2))
    await vi.advanceTimersByTimeAsync(0)
    resolve[0]!(answer(1))
    await vi.advanceTimersByTimeAsync(0)
    expect(preview.value?.matched).toBe(2)
  })

  it('drops the result at once after an edit and after closing', async () => {
    const { input, preview, loading } = setup(async () => answer(1))
    await vi.advanceTimersByTimeAsync(300)
    input.value = { category_id: 'c', priority: 100, counterparty: 'B' }
    expect(preview.value).toBeNull()
    await vi.advanceTimersByTimeAsync(300)
    input.value = undefined
    expect(preview.value).toBeNull()
    expect(loading.value).toBe(false)
  })

  it('keeps a failure until the next try', async () => {
    const send = vi.fn(async () => answer(1))
    send.mockRejectedValueOnce(new Error('down'))
    const { preview, failure, refresh } = setup(send)
    await vi.advanceTimersByTimeAsync(300)
    expect(failure.value).toBeInstanceOf(Error)
    await refresh()
    expect(failure.value).toBeNull()
    expect(preview.value?.matched).toBe(1)
  })

  it('adds a page of the same version and starts again for another', async () => {
    const page = (id: string) => [{ transaction: { id } }] as CategoryRulePreview['items']
    const send = vi
      .fn<(input: Value) => Promise<CategoryRulePreview>>()
      .mockResolvedValueOnce(answer(9, { items: page('1'), next_cursor: 'a' }))
      .mockResolvedValueOnce(answer(9, { items: page('2'), next_cursor: 'b' }))
      .mockResolvedValueOnce(answer(9, { items: page('3'), version: 'v2' }))
      .mockResolvedValueOnce(answer(8, { items: page('4'), version: 'v2' }))
    const { preview, more } = setup(send)
    const ids = () => preview.value?.items.map((item) => item.transaction.id)
    await vi.advanceTimersByTimeAsync(300)
    await more()
    expect(ids()).toEqual(['1', '2'])
    expect(send).toHaveBeenLastCalledWith(expect.objectContaining({ limit: 20, cursor: 'a' }))
    await more()
    await vi.advanceTimersByTimeAsync(0)
    expect(ids()).toEqual(['4'])
  })
})
