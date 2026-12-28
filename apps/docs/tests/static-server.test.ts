// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { test } from 'node:test'

test('documentation pages contain no reserved static-server markers', () => {
  for (const page of globSync(`${import.meta.dirname}/../../../docs/**/*.md`)) {
    assert.doesNotMatch(readFileSync(page, 'utf8'), /__ss_/i, page)
  }
})

test('the exported redirects point directly to files under one deployment base', () => {
  const read = (file: string) => readFileSync(new URL('../.output/public/' + file, import.meta.url), 'utf8')
  const root = read('index.html')
  assert.ok(root.includes('src="/__ss_base__/choose-language.js"'))
  assert.ok(read('choose-language.js').includes('/getting-started/run-cashflut'))
  for (const locale of ['en-US', 'de-DE']) {
    const path = locale + '/getting-started/run-cashflut'
    const target = '/__ss_base__/' + path
    const redirect = read(locale + '/index.html')
    assert.ok(redirect.includes(`url=${target}"`))
    assert.ok(redirect.includes(`href="${target}"`))
    assert.doesNotMatch(redirect, /<script/i)
    assert.ok(root.includes(`href="${target}"`))
    assert.ok(read(path + '/index.html').includes('<h1'))
    assert.ok(read(path + '.md').length > 0)
    for (const file of ['llms.txt', 'llms-full.txt']) {
      const content = read(file)
      assert.ok(content.includes(path))
      assert.ok(!content.includes('/' + locale + '.md'))
      assert.doesNotMatch(content, /^Source: https?:\/\/[^\s]+\/(?:en-US|de-DE)\/?$/m)
    }
  }
})
