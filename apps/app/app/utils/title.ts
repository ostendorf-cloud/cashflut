// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'

type TitleKey = Schemas['TitleKey']

/** What names a transaction. The API gives a text or a key. An answer kept from before has neither. */
export interface Titled {
  title?: string
  title_key?: TitleKey
  counterparty_name: string
  purpose?: string | null
  amount: string
}

/** The name of a transaction, with the label of its kind when the bank sent no text. */
export function transactionTitle(item: Titled, label: (key: TitleKey) => string): string {
  if (item.title) return item.title
  if (item.title_key) return label(item.title_key)
  const text = item.counterparty_name.trim() || item.purpose?.trim()
  return text || label(item.amount.startsWith('-') ? 'expense' : 'income')
}

/** The purpose, or nothing when it already is the title. */
export function purposeBelow(item: Titled, title: string): string {
  const purpose = item.purpose?.trim() ?? ''
  return purpose === title ? '' : purpose
}
