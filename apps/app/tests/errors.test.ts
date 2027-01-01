// SPDX-License-Identifier: Elastic-2.0

import { ApiError, toApiError } from '@cashflut/api-client'
import { describe, expect, it } from 'vitest'
import { errorMessage, isNotFound, syncErrorKey } from '../app/utils/errors'
import de from '../i18n/locales/de-DE.json'
import en from '../i18n/locales/en-US.json'

const problem = (code: string, extra: object = {}) =>
  toApiError(409, { title: code, status: 409, code, ...extra })

describe('errorMessage', () => {
  it.each([
    ['account_already_in_household', 'errors.code.accountAlreadyInHousehold'],
    ['account_connected', 'errors.code.accountConnected'],
    ['not_manager', 'errors.code.notManager'],
    ['shares_changed', 'errors.code.sharesChanged'],
    ['shares_exceed', 'errors.code.sharesExceed'],
    ['household_exists', 'errors.code.householdExists'],
    ['application_exists', 'errors.code.applicationExists'],
    ['application_in_use', 'errors.code.applicationInUse'],
    ['application_missing', 'errors.code.applicationMissing'],
    ['application_rejected', 'errors.code.applicationRejected'],
    ['connection_not_active', 'errors.code.connectionNotActive'],
    ['bank_unavailable', 'errors.code.bankUnavailable'],
    ['bank_rate_limited', 'errors.code.bankRateLimited'],
    ['account_exists', 'errors.code.accountExists'],
    ['transaction_not_manual', 'errors.code.transactionNotManual'],
    ['balance_conflict', 'errors.code.balanceConflict'],
    ['import_balance_conflict', 'errors.code.importBalanceConflict'],
    ['preview_changed', 'errors.code.previewChanged'],
    ['import_unreadable', 'errors.code.importUnreadable'],
    ['import_wrong_account', 'errors.code.importWrongAccount'],
    ['import_too_many_rows', 'errors.code.importTooManyRows'],
    ['ai_unavailable', 'errors.code.aiUnavailable'],
    ['ai_switched_off', 'errors.code.aiSwitchedOff'],
    ['question_running', 'errors.code.questionRunning'],
    ['account_depot_linked', 'errors.code.accountDepotLinked'],
    ['depot_part_linked', 'errors.code.depotPartLinked'],
    ['depot_unavailable', 'errors.code.depotUnavailable'],
    ['interest_term_overlaps', 'errors.code.interestTermOverlaps'],
  ])('has a text for %s', (code, key) => {
    expect(errorMessage(problem(code))).toEqual({ key, retryAt: null })
  })

  it('names when a sync is possible again', () => {
    const at = '2026-01-15T08:00:00Z'
    expect(errorMessage(problem('sync_limit_reached', { retry_at: at }))).toEqual({
      key: 'errors.code.syncLimitReached',
      retryAt: at,
    })
    expect(errorMessage(problem('sync_limit_reached')).key).toBe('errors.code.rateLimited')
    expect(errorMessage(problem('depot_rate_limited', { retry_at: at })).retryAt).toBe(at)
    expect(errorMessage(problem('depot_rate_limited')).key).toBe('errors.code.rateLimited')
  })

  it('has a general text for an unknown answer and for no answer', () => {
    expect(errorMessage(new ApiError(500, 'boom', null)).key).toBe('errors.code.server')
    expect(errorMessage(new TypeError('fetch')).key).toBe('errors.network')
  })

  it('knows an object that is not there', () => {
    expect(isNotFound(new ApiError(404, 'Not found', null))).toBe(true)
    expect(isNotFound(new ApiError(500, 'boom', null))).toBe(false)
  })

  it('has a text for every reason of a failed sync', () => {
    expect(syncErrorKey('bank_request_data_missing')).toBe('banks.syncError.bankRequestDataMissing')
    expect(syncErrorKey('bank_response_unreadable')).toBe('banks.syncError.bankResponseUnreadable')
    expect(syncErrorKey('bank_unavailable')).toBe('banks.syncError.bankUnavailable')
    expect(syncErrorKey('consent_expired')).toBe('banks.syncError.consentExpired')
    expect(syncErrorKey('something new')).toBe('banks.syncError.internal')
  })
})

describe('bank sync messages', () => {
  for (const [locale, messages] of Object.entries({ de, en })) {
    it(`distinguishes failures and counts skipped entries in ${locale}`, () => {
      const reasons = messages.banks.syncError
      expect(reasons.bankRequestDataMissing).not.toEqual(reasons.bankRateLimited)
      expect(messages.banks.connections.limit).toContain('{time}')
      expect(reasons.bankResponseUnreadable).not.toEqual(reasons.bankUnavailable)
      const forms = messages.account.unreadableEntries.split('|')
      expect(forms).toHaveLength(2)
      for (const form of forms) expect(form).toContain('{count}')
    })
  }
})
