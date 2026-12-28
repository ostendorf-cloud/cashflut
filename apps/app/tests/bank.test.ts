// SPDX-License-Identifier: Elastic-2.0

import type { BankConnection } from '@cashflut/api-client'
import { describe, expect, it } from 'vitest'
import {
  consentNotice,
  bankCatalog,
  countryOptions,
  searchBanks,
  looksLikePrivateKey,
  parseConsentResult,
  parseCountry,
  syncBlockedUntil,
} from '../app/utils/bank'

describe('bank access', () => {
  it('blocks a sync only until the time of the limit', () => {
    const connection = { next_sync_possible_at: '2026-01-15T08:00:00Z' } as BankConnection
    expect(syncBlockedUntil(connection, Date.parse('2026-01-15T07:00:00Z'))).toBe('2026-01-15T08:00:00Z')
    const expiry = Date.parse('2026-01-15T08:00:00Z')
    expect(syncBlockedUntil(connection, expiry)).toBeNull()
    const newRetry = '2026-01-15T10:00:00Z'
    expect(syncBlockedUntil(connection, expiry, newRetry)).toBe(newRetry)
    const scheduled = {
      next_sync_possible_at: null,
      next_scheduled_sync_at: '2026-01-16T08:00:00Z',
    } as BankConnection
    expect(syncBlockedUntil(scheduled, expiry - 1)).toBeNull()
    expect(syncBlockedUntil(scheduled, expiry - 1, connection.next_sync_possible_at)).toBe(
      connection.next_sync_possible_at,
    )
    expect(syncBlockedUntil(scheduled, expiry, connection.next_sync_possible_at)).toBeNull()
  })

  it('warns from 14 days before the end of a consent', () => {
    const now = Date.parse('2026-01-01T00:00:00Z')
    const notice = (state: BankConnection['state'], days: number | null) =>
      consentNotice(
        {
          state,
          consent_expires_at: days === null ? null : new Date(now + days * 86_400_000).toISOString(),
        } as BankConnection,
        now,
      )
    expect(notice('active', 15)).toBeNull()
    expect(notice('active', 14)).toBe('ending')
    expect(notice('active', 0)).toBe('ended')
    expect(notice('active', -1)).toBe('ended')
    expect(notice('active', null)).toBeNull()
    expect(notice('expired', -1)).toBe('ended')
    expect(notice('revoked', 100)).toBe('ended')
    expect(notice('pending', null)).toBeNull()
  })

  it('reads a country and a consent result', () => {
    expect(parseCountry(' de ')).toBe('DE')
    expect(parseCountry('DEU')).toBeNull()
    expect(parseConsentResult('refused')).toBe('refused')
    expect(parseConsentResult('depot_linked')).toBe('depot_linked')
    expect(parseConsentResult('other')).toBeNull()
  })

  it('accepts only a private key that the API takes', () => {
    const block = (body: string) => `-----BEGIN PRIVATE KEY-----\n${body}\n`
    expect(looksLikePrivateKey(block('abc'))).toBe(true)
    expect(looksLikePrivateKey('-----BEGIN CERTIFICATE-----')).toBe(false)
    expect(looksLikePrivateKey(block('a'.repeat(10_000)))).toBe(false)
  })
})

describe.each(['de-DE', 'en-US'])('bank search in %s', (locale) => {
  const names = ['Zentral München', 'Muenchen', 'Alpen München', 'München', 'Munchen', 'École', 'Aachen']
  const catalog = bankCatalog(
    names.map((name, index) => ({ name, country: 'DE', bic: index === 3 ? 'BYLADEMM' : undefined })),
    locale,
  )
  const search = (text: string) => searchBanks(catalog, text).map((bank) => bank.name)

  it('sorts folded names and preserves the order of ties', () => {
    expect(search('   ')).toEqual([
      'Aachen',
      'Alpen München',
      'École',
      'Muenchen',
      'München',
      'Munchen',
      'Zentral München',
    ])
    expect(search('ecole')).toEqual(['École'])
  })
  it.each(['MÜNCHEN', 'muenchen', 'MUNchen'])('ranks prefixes first for %s', (word) => {
    expect(search(word)).toEqual(['Muenchen', 'München', 'Munchen', 'Alpen München', 'Zentral München'])
    expect(search('  ' + word + '  \t ALP ')).toEqual(['Alpen München'])
    expect(search('alp ' + word)).toEqual(['Alpen München'])
    expect(search(word + ' lade')).toEqual(['München'])
    expect(search(word + ' missing')).toEqual([])
  })
  it('matches either spelling for each umlaut', () => {
    const entries = bankCatalog(
      ['Bär Köln Süd', 'Baer Koeln Sued'].map((name) => ({ name, country: 'DE' })),
      locale,
    )
    for (const input of ['baer koeln sued', 'süd bär köln', 'koln sud bar'])
      expect(searchBanks(entries, input)).toHaveLength(2)
  })
  it('puts Germany first and sorts the rest in the page language', () => {
    expect(countryOptions(['FR', 'AT', 'DE'], locale).map((x) => x.label)).toEqual(
      locale === 'de-DE' ? ['Deutschland', 'Frankreich', 'Österreich'] : ['Germany', 'Austria', 'France'],
    )
  })
})
