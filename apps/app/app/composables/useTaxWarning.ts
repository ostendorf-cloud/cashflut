// SPDX-License-Identifier: Elastic-2.0

import { product } from '../../shared/product'

/**
 * What a confirmation says about the tax marks that go with a deletion. The target is null while the
 * dialog is closed. The person cannot confirm until the count is there.
 */
export function useTaxWarning(target: () => TaxCountTarget | null) {
  const { t } = useI18n()
  const query = useTaxCountQuery(target)
  const state = computed(() =>
    countState(query.status.value, query.asyncStatus.value === 'loading', query.data.value?.marks),
  )
  const note = computed(() => {
    if (target() === null || state.value === 'none') return ''
    if (state.value === 'loading') return t('tax.warning.loading', { product })
    if (state.value === 'failed') return t('tax.warning.failed', { product })
    const { marks, receipts } = query.data.value ?? { marks: 0, receipts: 0 }
    const names = {
      marks: t('tax.count.marks', { count: marks }, marks),
      receipts: t('tax.count.receipts', { count: receipts }, receipts),
    }
    return `${t(receipts > 0 ? 'tax.warning.both' : 'tax.warning.marks', names)} ${t('tax.warning.members')}`
  })
  const blocked = computed(() => state.value === 'loading' || state.value === 'failed')
  const failed = computed(() => target() !== null && state.value === 'failed')
  return { note, blocked, failed, retry: query.refetch }
}
