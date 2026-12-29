// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { siteLocales } from '../site.ts'
import { buildVersion } from '../../../packages/version.ts'

test('only release versions get a tag URL', () => {
  for (const input of [undefined, '', '  ', 'dev', 'nightly', 'v1.2.3', '1.2.3+local']) {
    assert.deepEqual(buildVersion(input), { value: input?.trim() || 'dev', releaseNotesUrl: '' })
  }
  for (const value of ['1.2.3', '1.2.3-rc.1']) {
    assert.deepEqual(buildVersion(value), {
      value,
      releaseNotesUrl: `https://github.com/ostendorf-cloud/cashflut/releases/tag/v${value}`,
    })
  }
})

for (const locale of siteLocales) {
  test(`the ${locale} legal row names the Cashflut build`, () => {
    const html = readFileSync(
      new URL(`../.output/public/${locale}/getting-started/run-cashflut/index.html`, import.meta.url),
      'utf8',
    )
    const row = html.match(/data-cashflut-legal[^>]*>(.*?)<\/div>/s)?.[1]
    assert.ok(row)
    assert.equal(html.match(/data-cashflut-legal/g)?.length, 1)
    const value = process.env.VERSION?.trim() || 'dev'
    const release = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)
    assert.ok(row.includes(`aria-hidden="true">${release ? 'v' : ''}${value}</span>`))
    // A release build adds the link to its notes to the two legal links.
    assert.equal(row.match(/data-ss-any=/g)?.length, release ? 3 : 2)
    for (const page of ['imprint', 'privacy']) {
      assert.equal(row.split(`href="https://__ss_${page}_url__.invalid"`).length, 2)
    }
    const link = row.match(/<a [^>]*href="([^"]+)"[^>]*><span class="sr-only">([^<]+)<\/span>/)
    if (release) {
      assert.equal(link?.[1], `https://github.com/ostendorf-cloud/cashflut/releases/tag/v${value}`)
      assert.equal(
        link?.[2],
        `${locale === 'de-DE' ? 'Änderungen in' : 'Release notes for'} Cashflut ${value}`,
      )
    } else {
      assert.equal(link, null)
      assert.ok(row.includes(locale === 'de-DE' ? 'Cashflut-Entwicklungsstand' : 'Cashflut build'))
    }
  })
}
