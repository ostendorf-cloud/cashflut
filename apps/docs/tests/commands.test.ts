// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

function source(path: string) {
  return readFileSync(new URL('../../../' + path, import.meta.url), 'utf8')
}

for (const directory of ['docs', 'docs/de']) {
  test(`${directory} lists every CLI command and alias with a matching example`, () => {
    const usage = source('cmd/cashflut/main.go').match(/\busage\s*=.*<([^>]+)>/)
    assert.ok(usage?.[1])
    const page = source(`${directory}/04.reference/2.commands.md`)
    const rows = [...page.matchAll(/^\| `([^`]+)` \| .+ \| (.+) \|$/gm)]
    assert.deepEqual(rows.map((row) => row[1]).sort(), usage[1].split('|').sort())
    for (const row of rows) assert.equal(row[2], `\`cashflut ${row[1]}\``)
  })
}
