// SPDX-License-Identifier: Elastic-2.0

import { accountKinds, type Account } from '@cashflut/api-client'

/** The kinds a person can choose for an account. Cash and a depot have no IBAN. */
export function useAccountKinds(account: MaybeRefOrGetter<Account | undefined>) {
  const { t } = useI18n()
  return computed(() =>
    accountKinds.map((value) => ({
      value,
      label: t(`accountKind.${value}`),
      disabled: !!toValue(account)?.iban && (value === 'cash' || value === 'depot'),
    })),
  )
}
