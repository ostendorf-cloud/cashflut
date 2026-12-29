// SPDX-License-Identifier: Elastic-2.0

import { product } from '../../shared/product'

/**
 * What a confirmation says about the contract documents that go with a deletion. The target is null
 * while the dialog is closed. The person cannot confirm until the count is there.
 */
export function useDocumentWarning(target: () => DocumentCountTarget | null) {
  const { t } = useI18n()
  const query = useDocumentCountQuery(target)
  const state = computed(() =>
    countState(query.status.value, query.asyncStatus.value === 'loading', query.data.value?.documents),
  )
  const note = computed(() => {
    if (target() === null || state.value === 'none') return ''
    if (state.value === 'loading') return t('contracts.documents.warning.loading', { product })
    if (state.value === 'failed') return t('contracts.documents.warning.failed', { product })
    const count = query.data.value?.documents ?? 0
    return t('contracts.documents.warning.deleted', { count }, count)
  })
  const blocked = computed(() => state.value === 'loading' || state.value === 'failed')
  const failed = computed(() => target() !== null && state.value === 'failed')
  return { note, blocked, failed, retry: query.refetch }
}
