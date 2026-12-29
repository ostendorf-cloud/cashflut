// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { rootPage } from '../build/root-page.ts'

for (const base of ['', '/help/docs']) {
  test(`root chooses a first page under ${base || '/'} without competing redirects`, () => {
    const site = 'https://docs.example.com' + base
    const page = rootPage(site, base, 'en-US', 'example')
    const first = '/getting-started/run-cashflut'
    for (const locale of ['en-US', 'de-DE']) {
      assert.ok(page.includes(`href="${base}/${locale}${first}" lang="${locale}"`))
      assert.ok(page.includes(`hreflang="${locale}" href="${site}/${locale}${first}"`))
    }
    assert.ok(page.includes(`hreflang="x-default" href="${site}/en-US${first}"`))
    assert.ok(
      page.includes(`<noscript><meta http-equiv="refresh" content="0;url=${base}/en-US${first}"></noscript>`),
    )
    assert.equal(page.match(/http-equiv="refresh"/g)?.length, 1)
    assert.ok(page.includes('content="noindex, follow"'))
    assert.ok(page.includes(`<script src="${base}/choose-language.js"></script>`))
    assert.equal(page.toLowerCase().split('<script').length, 2)
  })
}
