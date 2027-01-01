// SPDX-License-Identifier: Elastic-2.0

import { ApiError, type ErrorCode } from '@cashflut/api-client'
import { messageKey } from './message-key'

// The keys are declared with messageKey, so that the i18n check can see them.
const byCode: Record<ErrorCode, string> = {
  invalid_request: messageKey('errors.code.invalidRequest'),
  unauthenticated: messageKey('errors.code.unauthenticated'),
  forbidden: messageKey('errors.code.forbidden'),
  not_found: messageKey('errors.code.notFound'),
  method_not_allowed: messageKey('errors.code.server'),
  too_large: messageKey('errors.code.tooLarge'),
  rate_limited: messageKey('errors.code.rateLimited'),
  internal: messageKey('errors.code.server'),
  unavailable: messageKey('errors.code.unavailable'),
  household_exists: messageKey('errors.code.householdExists'),
  account_already_in_household: messageKey('errors.code.accountAlreadyInHousehold'),
  account_connected: messageKey('errors.code.accountConnected'),
  not_manager: messageKey('errors.code.notManager'),
  shares_changed: messageKey('errors.code.sharesChanged'),
  shares_exceed: messageKey('errors.code.sharesExceed'),
  application_exists: messageKey('errors.code.applicationExists'),
  application_in_use: messageKey('errors.code.applicationInUse'),
  application_missing: messageKey('errors.code.applicationMissing'),
  application_rejected: messageKey('errors.code.applicationRejected'),
  connection_not_active: messageKey('errors.code.connectionNotActive'),
  sync_limit_reached: messageKey('errors.code.syncLimitReached'),
  bank_unavailable: messageKey('errors.code.bankUnavailable'),
  bank_rate_limited: messageKey('errors.code.bankRateLimited'),
  account_exists: messageKey('errors.code.accountExists'),
  transaction_not_manual: messageKey('errors.code.transactionNotManual'),
  document_manager_required: messageKey('errors.code.documentManager'),
  confirm_document_transfer: messageKey('errors.code.documentTransfer'),
  documents_changed: messageKey('errors.code.documentsChanged'),
  balance_conflict: messageKey('errors.code.balanceConflict'),
  arrangement_conflict: messageKey('errors.code.arrangementConflict'),
  import_balance_conflict: messageKey('errors.code.importBalanceConflict'),
  preview_changed: messageKey('errors.code.previewChanged'),
  import_unreadable: messageKey('errors.code.importUnreadable'),
  import_wrong_account: messageKey('errors.code.importWrongAccount'),
  import_too_many_rows: messageKey('errors.code.importTooManyRows'),
  category_in_use: messageKey('errors.code.categoryInUse'),
  category_fixed: messageKey('errors.code.categoryFixed'),
  limit_reached: messageKey('errors.code.limitReached'),
  budget_exists: messageKey('errors.code.budgetExists'),
  goal_account_used: messageKey('errors.code.goalAccountUsed'),
  project_closed: messageKey('errors.code.projectClosed'),
  ai_changed: messageKey('errors.code.aiChanged'),
  ai_forbidden: messageKey('errors.code.aiForbidden'),
  ai_unconfirmed: messageKey('errors.code.aiUnconfirmed'),
  ai_limit: messageKey('errors.code.aiLimit'),
  ai_unavailable: messageKey('errors.code.aiUnavailable'),
  ai_switched_off: messageKey('errors.code.aiSwitchedOff'),
  question_running: messageKey('errors.code.questionRunning'),
  tax_mark_exists: messageKey('errors.code.taxMarkExists'),
  tax_kind_exists: messageKey('errors.code.taxKindExists'),
  tax_kind_in_use: messageKey('errors.code.taxKindInUse'),
  file_type_unsupported: messageKey('errors.code.fileTypeUnsupported'),
  file_storage_unavailable: messageKey('errors.code.fileStorageUnavailable'),
  account_depot_linked: messageKey('errors.code.accountDepotLinked'),
  depot_busy: messageKey('errors.code.depotBusy'),
  depot_part_linked: messageKey('errors.code.depotPartLinked'),
  depot_part_unavailable: messageKey('errors.code.depotPartUnavailable'),
  depot_currency_mismatch: messageKey('errors.code.depotCurrencyMismatch'),
  depot_kind_mismatch: messageKey('errors.code.depotKindMismatch'),
  depot_account_unavailable: messageKey('errors.code.depotAccountUnavailable'),
  depot_unavailable: messageKey('errors.code.depotUnavailable'),
  depot_rate_limited: messageKey('errors.code.depotRateLimited'),
  interest_term_overlaps: messageKey('errors.code.interestTermOverlaps'),
}

export interface ErrorMessage {
  key: string
  /** When another manual read is allowed. Only set for `sync_limit_reached` and `depot_rate_limited`. */
  retryAt: string | null
}

/** The message of a failed request: one text per error code, one for an unreachable API. */
export function errorMessage(error: unknown): ErrorMessage {
  if (!(error instanceof ApiError)) return { key: messageKey('errors.network'), retryAt: null }
  const limited = error.code === 'sync_limit_reached' || error.code === 'depot_rate_limited'
  const retryAt = limited ? (error.problem?.retry_at ?? null) : null
  if (limited && !retryAt) {
    return { key: messageKey('errors.code.rateLimited'), retryAt: null }
  }
  return { key: (error.code && byCode[error.code]) || messageKey('errors.code.server'), retryAt }
}

export function isNotFound(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.status === 400)
}

const bySyncError: Record<string, string> = {
  consent_expired: messageKey('banks.syncError.consentExpired'),
  consent_revoked: messageKey('banks.syncError.consentRevoked'),
  consent_renewed: messageKey('banks.syncError.consentRenewed'),
  bank_rate_limited: messageKey('banks.syncError.bankRateLimited'),
  bank_request_data_missing: messageKey('banks.syncError.bankRequestDataMissing'),
  bank_response_unreadable: messageKey('banks.syncError.bankResponseUnreadable'),
  bank_unavailable: messageKey('banks.syncError.bankUnavailable'),
  internal: messageKey('banks.syncError.internal'),
}

/** The message key of the reason why the last sync failed. */
export function syncErrorKey(code: string | null): string {
  return (code && bySyncError[code]) || messageKey('banks.syncError.internal')
}
