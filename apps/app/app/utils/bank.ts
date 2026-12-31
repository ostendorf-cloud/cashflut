// SPDX-License-Identifier: Elastic-2.0

import type { Account, Bank, BankConnection } from '@cashflut/api-client'

/** Only a manual refusal blocks the button, even if a scheduled run finished later. */
export function syncBlockedUntil(
  connection: BankConnection,
  now: number,
  retryAt: string | null = null,
): string | null {
  const at = connection.next_sync_possible_at
  if (at && Date.parse(at) > now) return at
  return retryAt && Date.parse(retryAt) > now ? retryAt : null
}

/**
 * How long before the end of a consent the app warns. The server sends its push as early:
 * consentWarning in internal/push/push.go.
 */
const consentWarning = 14 * 86_400_000

export type ConsentNotice = 'ending' | 'ended'

/** Whether a person has to renew the consent of a connection: soon, now or not. */
export function consentNotice(connection: BankConnection, now: number): ConsentNotice | null {
  if (connection.state === 'expired' || connection.state === 'revoked') return 'ended'
  if (connection.state !== 'active' || !connection.consent_expires_at) return null
  const left = Date.parse(connection.consent_expires_at) - now
  if (left <= 0) return 'ended'
  return left <= consentWarning ? 'ending' : null
}

export function isSyncing(connection: BankConnection): boolean {
  return connection.last_run?.state === 'queued' || connection.last_run?.state === 'running'
}

/** A country as two capital letters, or null. */
export function parseCountry(value: unknown): string | null {
  const text = typeof value === 'string' ? value.trim().toUpperCase() : ''
  return /^[A-Z]{2}$/.test(text) ? text : null
}

const consentResults = ['connected', 'refused', 'failed', 'depot_linked'] as const
export type ConsentResult = (typeof consentResults)[number]

/** The result that the return from the bank puts into the address. */
export function parseConsentResult(value: unknown): ConsentResult | null {
  return consentResults.find((item) => item === value) ?? null
}

/** The most characters that the API takes for a private key. */
export const maxKeyLength = 10_000

/** True for a file that can be the private key: a PEM block of a private key. */
export function looksLikePrivateKey(text: string): boolean {
  return text.length <= maxKeyLength && /-----BEGIN [A-Z ]*PRIVATE KEY-----/.test(text)
}

function fold(text: string) {
  return text.toLowerCase().normalize('NFD').replace(/\p{M}/gu, '')
}

function germanKey(text: string) {
  return text.replace(/([aou])e/g, '$1')
}

/** Prepare and sort once. Typing only partitions the matching entries. */
export function bankCatalog(banks: Bank[], locale: string) {
  const collator = new Intl.Collator(locale, { sensitivity: 'base' })
  return banks
    .map((bank) => {
      const name = fold(bank.name)
      return { bank, name, key: germanKey(name), bic: fold(bank.bic ?? '') }
    })
    .sort((a, b) => collator.compare(a.key, b.key))
}

export function searchBanks(catalog: ReturnType<typeof bankCatalog>, input: string): Bank[] {
  const query = fold(input.trim())
  if (!query) return catalog.map(({ bank }) => bank)
  const words = query.split(/\s+/).map((word) => ({ word, key: germanKey(word) }))
  const first: Bank[] = []
  const rest: Bank[] = []
  for (const { bank, name, key, bic } of catalog) {
    if (!words.every((w) => name.includes(w.word) || key.includes(w.key) || bic.includes(w.word))) continue
    const prefix = words.some((w) => name.startsWith(w.word) || key.startsWith(w.key))
    ;(prefix ? first : rest).push(bank)
  }
  return first.concat(rest)
}

export function countryOptions(codes: string[], locale: string) {
  const names = new Intl.DisplayNames([locale], { type: 'region' })
  const collator = new Intl.Collator(locale)
  return codes
    .map((value) => ({ value, label: names.of(value) ?? value }))
    .sort((a, b) => (a.value === 'DE' ? -1 : b.value === 'DE' ? 1 : collator.compare(a.label, b.label)))
}

export function accountSubtitle(account: Pick<Account, 'institution'>, household?: string, manager?: string) {
  return [account.institution?.name, household, manager].filter(Boolean).join(' · ')
}
