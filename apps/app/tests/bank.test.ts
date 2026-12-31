// SPDX-License-Identifier: Elastic-2.0

import type { Account, BankConnection, DepotConnection, DepotPart } from '@cashflut/api-client'
import { describe, expect, it } from 'vitest'
import {
  accountSubtitle,
  consentNotice,
  bankCatalog,
  countryOptions,
  searchBanks,
  looksLikePrivateKey,
  parseConsentResult,
  parseCountry,
  syncBlockedUntil,
} from '../app/utils/bank'
import {
  accountsFor,
  depotBlockedUntil,
  depotErrorKey,
  isClientId,
  linkOf,
  parseDepotResult,
  partKindFor,
} from '../app/utils/depot'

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

describe('depots through Parqet', () => {
  const part = (type: DepotPart['type'], currency = 'EUR') => ({ type, currency }) as DepotPart
  const account = (id: string, kind: Account['kind'], extra: object = {}) =>
    ({
      id,
      kind,
      connected: false,
      managed_by: { user_id: 'me' },
      balances: [{ currency: 'EUR' }],
      ...extra,
    }) as unknown as Account

  it('knows the result of the return and a client ID', () => {
    expect(parseDepotResult('connected')).toBe('connected')
    expect(parseDepotResult('depot_linked')).toBeNull()
    expect(parseDepotResult(['connected'])).toBeNull()
    expect(isClientId('0196f3c2-ab')).toBe(true)
    for (const wrong of ['', 'a b', 'ä', 'x'.repeat(201)]) expect(isClientId(wrong)).toBe(false)
  })

  it('gives each kind of account its part', () => {
    expect(partKindFor(part('securities'), 'depot')).toBe('securities')
    expect(partKindFor(part('securities'), 'savings')).toBeNull()
    expect(partKindFor(part('cash'), 'savings')).toBe('savings')
    expect(partKindFor(part('cash'), 'current')).toBe('clearing')
    expect(partKindFor(part('cash'), 'depot')).toBeNull()
    expect(partKindFor(part('cash'), 'loan')).toBeNull()
  })

  it('offers only own accounts that have no other source', () => {
    const accounts = [
      account('free', 'depot'),
      account('kind', 'current'),
      account('bank', 'depot', { connected: true }),
      account('linked', 'depot', { valuation: { linked: true } }),
      account('ended', 'depot', { valuation: { linked: false } }),
      account('other person', 'depot', { managed_by: { user_id: 'you' } }),
      account('dollars', 'depot', { balances: [{ currency: 'USD' }] }),
      account('two currencies', 'depot', { balances: [{ currency: 'EUR' }, { currency: 'USD' }] }),
      account('no currency yet', 'depot', { currency_defaulted: true }),
    ]
    const ids = (item: DepotPart) => accountsFor(item, accounts, 'me').map((entry) => entry.id)
    expect(ids(part('securities'))).toEqual(['free', 'ended'])
    expect(ids(part('securities', 'USD'))).toEqual(['dollars'])
    expect(ids(part('cash'))).toEqual(['kind'])
  })

  it('finds a link by portfolio and part, and the end of a limit', () => {
    const connection = {
      retry_at: '2026-01-15T08:00:00Z',
      links: [{ portfolio_id: 'a', part_id: 'securities', account_id: '1' }],
    } as DepotConnection
    expect(linkOf(connection, 'a', 'securities')?.account_id).toBe('1')
    expect(linkOf(connection, 'b', 'securities')).toBeUndefined()
    const end = Date.parse('2026-01-15T08:00:00Z')
    expect(depotBlockedUntil(connection, end - 1)).toBe('2026-01-15T08:00:00Z')
    expect(depotBlockedUntil(connection, end)).toBeNull()
    expect(depotErrorKey('account_unavailable')).toBe('depots.error.accountUnavailable')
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

it('separates only present account details', () => {
  const empty = { institution: null }
  expect(accountSubtitle(empty)).toBe('')
  expect(accountSubtitle(empty, 'Household')).toBe('Household')
  expect(accountSubtitle(empty, '', 'Managed by Demo')).toBe('Managed by Demo')
  for (const name of ['Demo Bank', 'Scalable Capital']) {
    const account = { institution: { name, country: 'DE' } }
    expect(accountSubtitle(account)).toBe(name)
    expect(accountSubtitle(account, 'Household')).toBe(name + ' · Household')
  }
})
