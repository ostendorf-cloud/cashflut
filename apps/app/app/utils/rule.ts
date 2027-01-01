// SPDX-License-Identifier: Elastic-2.0

import type { CategoryRule, CategoryRuleInput, Schemas } from '@cashflut/api-client'
import { formatAmount } from './amount'
import { messageKey } from './message-key'

export type RuleDirection = Schemas['CategoryRuleDirection']

/** The fields of the form of a rule, as the person typed them. */
export interface RuleForm {
  category_id: string
  priority: string
  counterparty: string
  counterparty_iban: string
  purpose: string
  amount_min: string
  amount_max: string
  merchant_category_code: string
  direction: RuleDirection
}

export const emptyRule: RuleForm = {
  category_id: '',
  priority: '100',
  counterparty: '',
  counterparty_iban: '',
  purpose: '',
  amount_min: '',
  amount_max: '',
  merchant_category_code: '',
  direction: 'both',
}

export type RuleErrors = Partial<Record<keyof RuleForm | 'conditions', string>>

const amount = /^\d{1,15}(\.\d{1,4})?$/

// An amount in ten thousandths, so that two of them compare without a float.
function scaled(value: string): bigint {
  const [whole = '0', fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(4, '0'))
}

/** The request of a rule, or what is wrong with the form. A comma is read as a decimal point. */
export function ruleInput(form: RuleForm): { input?: CategoryRuleInput; errors: RuleErrors } {
  const errors: RuleErrors = {}
  const text = (value: string) => value.trim() || null
  const counterparty = text(form.counterparty)
  const counterpartyIban = text(form.counterparty_iban.replaceAll(' ', '').toUpperCase())
  const purpose = text(form.purpose)
  const min = text(form.amount_min.replace(',', '.'))
  const max = text(form.amount_max.replace(',', '.'))
  const code = text(form.merchant_category_code)

  if (!form.category_id) errors.category_id = messageKey('rule.error.category')
  const priority = Number(form.priority.trim())
  if (!/^\d+$/.test(form.priority.trim()) || priority < 1 || priority > 1000) {
    errors.priority = messageKey('rule.error.priority')
  }
  if (counterpartyIban && !/^[A-Z0-9]{1,34}$/.test(counterpartyIban)) {
    errors.counterparty_iban = messageKey('rule.error.iban')
  }
  if (min && !amount.test(min)) errors.amount_min = messageKey('rule.error.amount')
  if (max && !amount.test(max)) errors.amount_max = messageKey('rule.error.amount')
  if (min && max && !errors.amount_min && !errors.amount_max && scaled(min) > scaled(max)) {
    errors.amount_max = messageKey('rule.error.range')
  }
  if (code && !/^\d{4}$/.test(code)) errors.merchant_category_code = messageKey('rule.error.code')
  if (![counterparty, counterpartyIban, purpose, min, max, code].some(Boolean)) {
    errors.conditions = messageKey('rule.error.conditions')
  }
  if (Object.keys(errors).length > 0) return { errors }
  return {
    errors,
    input: {
      category_id: form.category_id,
      priority,
      counterparty,
      counterparty_iban: counterpartyIban,
      purpose,
      amount_min: min,
      amount_max: max,
      merchant_category_code: code,
      direction: form.direction,
    },
  }
}

/** The direction that fits a booking. One of zero fits only a rule for both. */
export function directionOf(amount: string): RuleDirection {
  if (!/[1-9]/.test(amount)) return 'both'
  return amount.startsWith('-') ? 'cost' : 'income'
}

// The merchant types people meet most, by the codes of ISO 18245.
const merchantTypes = new Set(
  '4111 4121 4511 4814 4900 5311 5411 5462 5541 5542 5651 5732 5812 5814 5912 5942 7011 7523 7832 8011'.split(
    ' ',
  ),
)

/**
 * The amounts of a rule in short. A rule holds no currency and compares the booked number. The list
 * writes euros, the currency of the reports.
 */
function bounds(locale: string, t: Translate, min?: string | null, max?: string | null): string[] {
  const money = (value: string) => formatAmount(locale, value, 'EUR', { short: true })
  if (min && max) {
    // A currency behind the amount is written once: 5 to 20 €.
    return [t('rules.condition.amountRange', { min: money(min).replace(/\s€$/, ''), max: money(max) })]
  }
  if (min) return [t('rules.condition.amountMin', { value: money(min) })]
  return max ? [t('rules.condition.amountMax', { value: money(max) })] : []
}

type Translate = (key: string, named: Record<string, string>) => string

/** The conditions of a rule in short. All of them must hold. */
export function ruleConditions(rule: CategoryRule, locale: string, t: Translate): string[] {
  const { counterparty, counterparty_iban: iban, purpose, merchant_category_code: code } = rule
  const out: string[] = []
  if (counterparty) out.push(t('rules.condition.counterparty', { value: counterparty }))
  if (iban) {
    const value = iban.length > 10 ? `${iban.slice(0, 4)} … ${iban.slice(-4)}` : iban
    out.push(t('rules.condition.iban', { value }))
  }
  if (purpose) out.push(t('rules.condition.purpose', { value: purpose }))
  out.push(...bounds(locale, t, rule.amount_min, rule.amount_max))
  if (code) {
    const value = merchantTypes.has(code) ? `${code} ${t(`merchantType.${code}`, {})}` : code
    out.push(t('rules.condition.code', { value }))
  }
  return out
}

/** True when one of the texts holds the search term, without regard to case. */
export function searchHit(texts: (string | null | undefined)[], term: string, locale: string): boolean {
  const needle = term.trim().toLocaleLowerCase(locale)
  return texts.some((text) => text?.toLocaleLowerCase(locale).includes(needle))
}

/** A rule for both directions belongs to each of them. */
export function inDirection(rule: Pick<CategoryRule, 'direction'>, direction?: RuleDirection): boolean {
  const own = rule.direction ?? 'both'
  return own === 'both' || !direction || direction === 'both' || own === direction
}
