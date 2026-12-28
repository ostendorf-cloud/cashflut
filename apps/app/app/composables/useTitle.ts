// SPDX-License-Identifier: Elastic-2.0

/** Names a transaction in the language of the app. */
export function useTitle() {
  const { t } = useI18n()
  const titleOf = (item: Titled) => transactionTitle(item, (key) => t(`transactionTitle.${key}`))
  const purposeOf = (item: Titled) => purposeBelow(item, titleOf(item))
  return { titleOf, purposeOf }
}
