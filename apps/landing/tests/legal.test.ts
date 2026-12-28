// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { browserStorage, privacySections } from '../app/legal/text'

// The German text is the binding one, so the English one has to say the same: the same sections,
// features and paragraphs, with the same names of cookies and of what the browser stores.
const names = (text: string) =>
  [...text.matchAll(/[„"]((?:__Host-|cashflut-|sidebar_|duxt|nuxt|content_)[A-Za-z0-9_:-]*)[“"]/g)]
    .map((match) => match[1])
    .sort()
const german = privacySections['de-DE']
const english = privacySections['en-US']

describe('the own text of the privacy page', () => {
  it('names the product in both languages', () => {
    for (const sections of [german, english]) {
      expect(sections[0]?.paragraphs.join(' ')).toContain('Cashflut')
      expect(JSON.stringify(sections)).not.toContain('{product}')
    }
  })

  it('has the sections of this product in both languages', () => {
    expect(german.map(({ id, feature }) => (feature ? `${id}: ${feature}` : id))).toEqual([
      'scope',
      'account',
      'bank-access',
      'depots',
      'finances',
      'household',
      'files: files',
      'push: push',
      'model',
      'third-parties',
      'deletion',
      'api-log',
      'cookies',
    ])
    expect(english.map(({ id, feature }) => [id, feature])).toEqual(
      german.map(({ id, feature }) => [id, feature]),
    )
  })

  it('has the same paragraphs and names in each section', () => {
    for (const [index, section] of german.entries()) {
      expect(english[index]!.paragraphs.map(names), section.id).toEqual(section.paragraphs.map(names))
    }
    expect(german.flatMap((section) => section.paragraphs.flatMap(names))).toHaveLength(5)
  })

  it.each([
    ['de-DE', 'Sprache der App', 'Bankverbindung', 'erneut'],
    ['en-US', 'app language', 'bank connection', 'again'],
  ] as const)('describes the data and the limits of cleanup in %s', (locale, language, bank, retry) => {
    const section = (id: string) =>
      privacySections[locale].find((item) => item.id === id)!.paragraphs.join(' ')
    expect(section('bank-access')).toContain(language)
    expect(section('push')).toContain('90')
    expect(section('push')).toContain(bank)
    expect(section('push')).toContain(retry)
    expect(browserStorage[locale].push).toContain(retry)
    expect(section('api-log')).toMatch(/IPv4.*IPv6.*\/64/)
  })

  it('has the same names on the browser storage', () => {
    expect(names(browserStorage['de-DE'].push)).toEqual(['cashflut-push-subscription'])
    expect(names(browserStorage['en-US'].push)).toEqual(names(browserStorage['de-DE'].push))
    expect(names(browserStorage['en-US'].app)).toEqual(names(browserStorage['de-DE'].app))
    expect(names(browserStorage['de-DE'].docs)).toHaveLength(4)
    expect(names(browserStorage['en-US'].docs)).toEqual(names(browserStorage['de-DE'].docs))
  })
})
