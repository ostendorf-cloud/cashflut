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
  it('has the sections of this product in both languages', () => {
    expect(german.map(({ id, feature }) => (feature ? `${id}: ${feature}` : id))).toEqual([
      'scope',
      'account',
      'bank-access',
      'finances',
      'household',
      'files: files',
      'push: push',
      'model: model',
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

  it('has the same names on the browser storage', () => {
    expect(names(browserStorage['de-DE'].push)).toEqual(['cashflut-push-subscription'])
    expect(names(browserStorage['en-US'].push)).toEqual(names(browserStorage['de-DE'].push))
    expect(names(browserStorage['en-US'].app)).toEqual(names(browserStorage['de-DE'].app))
    expect(names(browserStorage['de-DE'].docs)).toHaveLength(4)
    expect(names(browserStorage['en-US'].docs)).toEqual(names(browserStorage['de-DE'].docs))
  })
})
