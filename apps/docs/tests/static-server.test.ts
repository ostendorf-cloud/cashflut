// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

test('documentation pages contain no reserved static-server markers', () => {
  for (const page of globSync(`${import.meta.dirname}/../../../docs/**/*.md`)) {
    assert.doesNotMatch(readFileSync(page, 'utf8'), /__ss_/i, page)
  }
})
