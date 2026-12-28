// SPDX-License-Identifier: Elastic-2.0

import type { Account, DepotConnection, DepotPart, DepotPartKind, Schemas } from '@cashflut/api-client'
import { messageKey } from './message-key'

const depotResults = ['connected', 'refused', 'failed'] as const
export type DepotResult = (typeof depotResults)[number]

/** The result that the return from Parqet puts into the address. */
export function parseDepotResult(value: unknown): DepotResult | null {
  return depotResults.find((item) => item === value) ?? null
}

/** True for a client ID that the API takes. */
export function isClientId(value: string): boolean {
  return /^[\x21-\x7e]{1,200}$/.test(value)
}

/**
 * What an account of this kind takes from a part, or null when they do not fit. The server has the
 * same rule: FitsPart in internal/account/valuation.go.
 */
export function partKindFor(part: Pick<DepotPart, 'type'>, kind: Account['kind']): DepotPartKind | null {
  if (part.type === 'securities') return kind === 'depot' ? 'securities' : null
  if (kind === 'savings' || kind === 'fixed_term') return 'savings'
  return kind === 'current' || kind === 'cash' || kind === 'other' ? 'clearing' : null
}

/** The accounts that can take their value from a part: own, in its currency and without another source. */
export function accountsFor(part: DepotPart, accounts: Account[], userId: string): Account[] {
  return accounts.filter(
    (account) =>
      account.managed_by.user_id === userId &&
      !account.connected &&
      !account.currency_defaulted &&
      !account.valuation?.linked &&
      account.balances.length === 1 &&
      account.balances[0]?.currency === part.currency &&
      partKindFor(part, account.kind) !== null,
  )
}

/** The link of a part, from the connection, which the live events keep current. */
export function linkOf(connection: DepotConnection, portfolioId: string, partId: string) {
  return connection.links.find((link) => link.portfolio_id === portfolioId && link.part_id === partId)
}

/** Until when Parqet asked for no request, or null. */
export function depotBlockedUntil(connection: DepotConnection, now: number): string | null {
  return connection.retry_at && Date.parse(connection.retry_at) > now ? connection.retry_at : null
}

const byReadError: Record<Schemas['DepotReadError'], string> = {
  provider_unavailable: messageKey('depots.error.providerUnavailable'),
  provider_rate_limited: messageKey('depots.error.providerRateLimited'),
  provider_unreadable: messageKey('depots.error.providerUnreadable'),
  account_unavailable: messageKey('depots.error.accountUnavailable'),
  reconnect_required: messageKey('depots.error.reconnectRequired'),
  internal: messageKey('depots.error.internal'),
}

/** The message key of the reason why the last read failed. */
export function depotErrorKey(code: Schemas['DepotReadError']): string {
  return byReadError[code] ?? byReadError.internal
}

const byStaleReason: Record<Schemas['StaleReason'], string> = {
  read_failed: messageKey('valuation.reason.readFailed'),
  read_missed: messageKey('valuation.reason.readMissed'),
  quote_old: messageKey('valuation.reason.quoteOld'),
  broker_old: messageKey('valuation.reason.brokerOld'),
}

export function staleReasonKey(reason: Schemas['StaleReason']): string {
  return byStaleReason[reason]
}
