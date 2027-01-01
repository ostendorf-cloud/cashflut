// SPDX-License-Identifier: Elastic-2.0

// How the mock API sorts transactions by rules, and the rules of the accepted draft.
import type { Schemas } from '../../../packages/api-client/src/index.ts'
import { categoryId, day, id, personalSpace } from './data.ts'

type Rule = Schemas['CategoryRuleInput'] & { id: string; space_id: string }
type Transaction = Schemas['Transaction']

const holds = (text: string, part?: string | null) => !part || text.toLowerCase().includes(part.toLowerCase())

export function matches(rule: Rule, entry: Transaction): boolean {
  const size = Number(entry.amount.replace('-', ''))
  const direction = Number(entry.amount) < 0 ? 'cost' : Number(entry.amount) > 0 ? 'income' : 'both'
  return (
    rule.space_id === entry.space_id &&
    [undefined, 'both', direction].includes(rule.direction) &&
    holds(entry.counterparty_name, rule.counterparty) &&
    holds(entry.purpose, rule.purpose) &&
    (!rule.counterparty_iban || rule.counterparty_iban === entry.counterparty_iban) &&
    (!rule.merchant_category_code || rule.merchant_category_code === entry.merchant_category_code) &&
    size >= Number(rule.amount_min ?? 0) &&
    size <= Number(rule.amount_max ?? Infinity)
  )
}

/** The rule that sorts a transaction. The smallest priority wins, then the newest rule. */
export function winner(rules: Rule[], entry: Transaction): Rule | undefined {
  return rules
    .filter((rule) => matches(rule, entry))
    .sort((a, b) => (a.priority ?? 100) - (b.priority ?? 100) || b.id.localeCompare(a.id))[0]
}

/** The category after sorting. A value set by hand stays. */
export function sorted(
  rules: Rule[],
  entry: Transaction,
): Pick<Transaction, 'category_id' | 'category_source'> {
  if (entry.category_source === 'manual')
    return { category_id: entry.category_id, category_source: entry.category_source }
  const rule = winner(rules, entry)
  return { category_id: rule?.category_id ?? null, category_source: rule ? 'rule' : null }
}

const categories = [
  [50, 'Erstattungen', 'income', 'disc', 'blue'],
  [51, 'Einkaufen', 'spending', 'cart', 'orange'],
  [52, 'Lebensmittel', 'spending', 'cart', 'green'],
  [53, 'Miete', 'spending', 'house', 'violet'],
  [54, 'Gehalt', 'income', 'banknote', 'green'],
  [55, 'Streaming', 'spending', 'film', 'pink'],
  [56, 'Auto', 'spending', 'bike', 'amber'],
  [57, 'Sonstiges', 'spending', 'more', 'slate'],
] as const

/** The seven rules of the draft, in its order, and the payments that its panel shows. */
export function rulesPicture(state: {
  categories: Schemas['Category'][]
  rules: Schemas['CategoryRule'][]
  transactions: Transaction[]
}) {
  const space_id = personalSpace.id
  const own = (n: number) => categoryId(space_id, n)
  state.categories.push(
    ...categories.map(([n, name, kind, icon, color]) => ({
      id: own(n),
      space_id,
      parent_id: null,
      key: null,
      name,
      kind,
      icon,
      color,
    })),
  )
  const conditions: [number, Partial<Schemas['CategoryRule']>][] = [
    [50, { direction: 'income', counterparty: 'Musterkauf' }],
    [51, { direction: 'cost', counterparty: 'Musterkauf' }],
    [52, { direction: 'cost', counterparty: 'Frischmarkt' }],
    [53, { direction: 'cost', counterparty: 'Hausverwaltung', amount_min: '500.0000' }],
    [54, { direction: 'income', counterparty_iban: 'DE00000000000000000000' }],
    [55, { direction: 'both', purpose: 'Abo', amount_min: '5.0000', amount_max: '20.0000' }],
    [56, { direction: 'cost', merchant_category_code: '5541' }],
  ]
  state.rules = conditions.map(([n, input], i) => ({
    id: id(79 - i),
    space_id,
    category_id: own(n),
    priority: 100,
    counterparty: null,
    counterparty_iban: null,
    purpose: null,
    amount_min: null,
    amount_max: null,
    merchant_category_code: null,
    ...input,
  }))
  const payments: [string, string, number, Transaction['category_source']][] = [
    ['Musterkauf Marktplatz', '-34.90', 57, 'ai'],
    ['Musterkauf', '12.49', 50, 'rule'],
    ['Musterkauf', '-12.49', 57, 'ai'],
    ['Musterkauf', '-58.00', 51, 'rule'],
    ['Musterkauf', '-20.00', 52, 'manual'],
  ]
  const shape = state.transactions.find((entry) => entry.space_id === space_id)!
  state.transactions = payments.map(([counterparty_name, amount, n, category_source], i) => ({
    ...shape,
    id: id(4000 + i),
    booking_date: day(Date.now(), -4 - i * 7),
    value_date: day(Date.now(), -4 - i * 7),
    counterparty_name,
    amount,
    purpose: '',
    category_id: own(n),
    category_source,
    project_ids: [],
  }))
}
