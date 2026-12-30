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
  const reviewed = ref<string>()
  watchEffect(() => {
    if (!target()) reviewed.value = undefined
    else if (!reviewed.value && !['loading', 'failed'].includes(state.value)) {
      reviewed.value = query.data.value?.document_set
    }
  })
  const changed = computed(() => !!reviewed.value && reviewed.value !== query.data.value?.document_set)
  const note = computed(() => {
    if (changed.value) return t('errors.code.documentsChanged')
    if (target() === null || state.value === 'none') return ''
    if (state.value === 'loading') return t('contracts.documents.warning.loading', { product })
    if (state.value === 'failed') return t('contracts.documents.warning.failed', { product })
    const count = query.data.value?.documents ?? 0
    return t('contracts.documents.warning.deleted', { count }, count)
  })
  const blocked = computed(() => changed.value || state.value === 'loading' || state.value === 'failed')
  const failed = computed(() => target() !== null && state.value === 'failed')
  const documentSet = computed(() => (target() && !blocked.value ? reviewed.value : undefined))
  return { documentSet, note, blocked, failed, retry: query.refetch }
}
