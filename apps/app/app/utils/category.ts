// SPDX-License-Identifier: Elastic-2.0

import type { Category, Transaction } from '@cashflut/api-client'
import { directionOf, type RuleDirection } from './rule'

type Translate = (key: string) => string

/** The message key of the name of a category of the starting set. */
export function categoryNameKey(key: string): string {
  return `categoryName.${key.replace('.', '_')}`
}

/**
 * The name a person gave the category, else the translated name of its key. No category is
 * Unsorted. In a household, transfers are the ones between the accounts of the household.
 */
export function categoryLabel(
  t: Translate,
  category: Category | undefined,
  householdId?: string,
  siblings: Category[] = [],
): string {
  if (category?.name) return category.name
  if (!category?.key) return t('category.unsorted')
  if (category.key === 'transfers' && category.space_id === householdId) {
    return t('categoryName.transfers_household')
  }
  const label = t(categoryNameKey(category.key))
  if (
    (category.key === 'gifts' || category.key === 'leisure.subscriptions') &&
    siblings.some(
      (c) =>
        c.space_id === category.space_id &&
        c.kind === category.kind &&
        c.parent_id === category.parent_id &&
        sameName(c.name, label),
    )
  ) {
    return category.key === 'gifts' ? t('categoryReview.oldGifts') : t('categoryReview.oldSubscriptions')
  }
  return label
}

/** Transfers and contributions have no subcategory and are not deleted. */
export function isFixed(category: Category): boolean {
  return category.key === 'transfers' || category.key === 'contributions'
}

export interface CategoryNode {
  category: Category
  children: Category[]
}

/** The main categories with their subcategories, in the order of the list. */
export function categoryTree(categories: Category[]): CategoryNode[] {
  return categories
    .filter((category) => category.parent_id === null)
    .map((category) => ({
      category,
      children: categories.filter((child) => child.parent_id === category.id),
    }))
}

/** The options of a select in two levels. A subcategory also names its main category. */
export function categoryOptions(
  categories: Category[],
  label: (category: Category) => string,
): { value: string; label: string }[] {
  return categoryTree(categories).flatMap(({ category, children }) => [
    { value: category.id, label: label(category) },
    ...children.map((child) => ({ value: child.id, label: `${label(category)} › ${label(child)}` })),
  ])
}

export interface RuleDraft {
  counterparty_iban?: string
  counterparty?: string
  purpose?: string
  direction?: RuleDirection
}

/**
 * The first condition of a rule made from a transaction: the IBAN, else the name, else the purpose,
 * else the title the person reads, which a rule compares like a name. The rule sorts the direction of
 * the transaction, so that a refund from the same shop keeps its category.
 */
export function draftRule(transaction: Transaction, title: string): RuleDraft {
  const direction = directionOf(transaction.amount)
  if (transaction.counterparty_iban) return { direction, counterparty_iban: transaction.counterparty_iban }
  const name = transaction.counterparty_name.trim()
  if (name) return { direction, counterparty: name.slice(0, 200) }
  const purpose = transaction.purpose.trim()
  if (purpose) return { direction, purpose: purpose.slice(0, 200) }
  return { direction, counterparty: title.trim().slice(0, 200) }
}

function sameName(name: string | null, label: string) {
  return name?.trim().toLowerCase() === label.trim().toLowerCase()
}

// Match only within the selected space. Multiple custom matches need a person's choice.
type Names = (key: string) => string[]
function target(categories: Category[], key: string, names: Names): Category | undefined {
  const keyed = categories.find((c) => c.kind === 'spending' && c.key === key)
  if (keyed) return keyed
  const parent = key.includes('.') ? target(categories, key.split('.')[0]!, names)?.id : null
  if (parent === undefined) return undefined
  const candidates = categories.filter((c) => c.kind === 'spending' && c.parent_id === parent)
  const labels = names(categoryNameKey(key))
  const matches = candidates.filter((c) => labels.some((label) => sameName(c.name, label)))
  return matches.length === 1 ? matches[0] : undefined
}

export function starterRules(categories: Category[], t: Translate, names: Names) {
  const examples = [
    ['living.food_delivery', 'counterparty', t('starter.examples.living_food_delivery')],
    ['mobility.parking', 'counterparty', t('starter.examples.mobility_parking')],
    [
      'mobility.car_sharing_and_rental',
      'counterparty',
      t('starter.examples.mobility_car_sharing_and_rental'),
    ],
    [
      'mobility.repairs_and_maintenance',
      'counterparty',
      t('starter.examples.mobility_repairs_and_maintenance'),
    ],
    ['digital.apps_and_software', 'purpose', t('starter.examples.digital_apps_and_software')],
    ['digital.servers_and_domains', 'purpose', t('starter.examples.digital_servers_and_domains')],
    ['digital.ai_services', 'purpose', t('starter.examples.digital_ai_services')],
    ['leisure.subscriptions', 'counterparty', t('starter.examples.leisure_subscriptions')],
    ['gifts', 'purpose', t('starter.examples.gifts')],
    ['donations', 'purpose', t('starter.examples.donations')],
  ] as const
  const drafts: (RuleDraft & { category_id: string })[] = []
  for (const [key, field, value] of examples) {
    const category = target(categories, key, names)
    if (category) drafts.push({ category_id: category.id, [field]: value })
  }
  return drafts
}

/** Pending proposals are already counted in the payments that need a decision. */
export function sortingBadge(...pages: ({ unsorted: number; suggested: number } | undefined)[]) {
  return pages.reduce((sum, page) => sum + (page ? page.unsorted + page.suggested : 0), 0)
}
