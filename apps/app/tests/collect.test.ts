// SPDX-License-Identifier: Elastic-2.0

import { expect, it } from 'vitest'
import { collect, collectCatalog } from '../app/utils/collect'
import { bankCatalog, searchBanks } from '../app/utils/bank'

it('can search beyond the default 25 pages only in a complete catalog', async () => {
  const read = async (cursor?: string) => {
    const offset = Number(cursor ?? 0)
    return {
      items: Array.from({ length: 200 }, (_, i) => ({ name: 'Bank ' + (offset + i), country: 'DE' })),
      next_cursor: offset === 5000 ? null : String(offset + 200),
    }
  }
  expect((await collect(read)).more).toBe(true)
  const all = await collectCatalog(read)
  expect(searchBanks(bankCatalog(all.items, 'en-US'), '5199')).toEqual([{ name: 'Bank 5199', country: 'DE' }])
})
it('rejects a cursor cycle instead of returning partial results', async () => {
  await expect(
    collectCatalog(async (cursor) => ({ items: [], next_cursor: cursor === 'a' ? 'b' : 'a' })),
  ).rejects.toThrow('pagination')
})

it('requires an explicit end of the catalog', async () => {
  await expect(collectCatalog(async () => ({ items: [] }))).rejects.toThrow('pagination')
})
