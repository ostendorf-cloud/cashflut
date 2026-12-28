// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { buildHead, robotsTxt, sitemapXml } from '../shared/seo'
import { readSettings } from '../shared/settings'

const settings = readSettings({})
const head = (path: string) =>
  buildHead({ settings, locale: 'de-DE', path, title: 'Titel', description: 'Text' })

describe('the head of a page', () => {
  it('has addresses that end in a slash, one for each language and the default', () => {
    expect(head('/imprint').link).toEqual([
      { rel: 'canonical', href: 'https://cashflut.de/de-DE/imprint/' },
      { rel: 'alternate', hreflang: 'en-US', href: 'https://cashflut.de/en-US/imprint/' },
      { rel: 'alternate', hreflang: 'de-DE', href: 'https://cashflut.de/de-DE/imprint/' },
      { rel: 'alternate', hreflang: 'x-default', href: 'https://cashflut.de/en-US/imprint/' },
    ])
  })

  it('presents the software on the start page only', () => {
    expect(head('').meta).toContainEqual({ property: 'og:site_name', content: 'Cashflut' })
    expect(head('').script[0]?.innerHTML).toContain('"name":"Cashflut"')
    expect(head('').script[0]?.innerHTML).toContain('"FinanceApplication"')
    expect(head('/privacy').script).toEqual([])
  })
})

describe('the files for search engines', () => {
  it('lists the start page and the legal pages of both languages', () => {
    const pages = [...sitemapXml(settings).matchAll(/<loc>(.*?)<\/loc>/g)].map((match) => match[1])
    expect(pages).toEqual(
      ['', 'imprint/', 'privacy/'].flatMap((path) =>
        ['en-US', 'de-DE'].map((locale) => `https://cashflut.de/${locale}/${path}`),
      ),
    )
  })

  it('names the sitemap', () => {
    expect(robotsTxt(settings)).toContain('Sitemap: https://cashflut.de/sitemap.xml')
  })
})
