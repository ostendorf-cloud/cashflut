// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { docsLink, readSettings } from '../shared/settings'

describe('the settings', () => {
  it('has the addresses of cashflut.de by default and no legal address', () => {
    expect(readSettings({})).toEqual({
      siteUrl: 'https://cashflut.de',
      appUrl: 'https://app.cashflut.de',
      docsUrl: 'https://docs.cashflut.de',
      repositoryUrl: 'https://github.com/ostendorf-cloud/cashflut',
      imprintUrl: '',
      privacyUrl: '',
      basePath: '',
    })
  })

  it('keeps a legal address empty and drops the slash at the end of an address', () => {
    const settings = readSettings({ IMPRINT_URL: ' ', SITE_URL: 'https://example.com/site/' })
    expect(settings.imprintUrl).toBe('')
    expect(settings.siteUrl).toBe('https://example.com/site')
  })

  it.each(['example.com', 'ftp://example.com', 'https://example.com/?a=1'])('refuses %s', (address) => {
    expect(() => readSettings({ PRIVACY_URL: address })).toThrow('PRIVACY_URL')
  })
})

describe('a link to the documentation', () => {
  it.each(['en-US', 'de-DE'])('carries the language, %s too', (locale) => {
    expect(docsLink(readSettings({}), locale, '/getting-started/run-cashflut')).toBe(
      `https://docs.cashflut.de/${locale}/getting-started/run-cashflut/`,
    )
  })
})
