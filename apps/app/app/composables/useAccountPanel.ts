// SPDX-License-Identifier: Elastic-2.0

import { useAccounts, type AccountConfig, type ProviderReturn } from '#ui/accounts'

const actions = { apiKeys: false, confirmationMail: false }

/** The account of the person as the UI library reads and changes it, one state per page. */
export function useAccountPanel(returnTo?: string, handoff?: ProviderReturn) {
  const { $accounts } = useNuxtApp()
  const { t, locale } = useI18n()
  const labels = useAccountLabels()
  const notify = useNotify()
  const documentSet = ref<string>()
  const config: AccountConfig = {
    ...$accounts,
    ...(returnTo ? { returnTo } : {}),
    fetch(request) {
      if (
        request.method === 'POST' &&
        new URL(request.url).pathname === $accounts.mount + '/v1/accounts/current/deletion' &&
        documentSet.value
      ) {
        request.headers.set('X-Document-Set', documentSet.value)
      }
      return ($accounts.fetch ?? fetch)(request)
    },
  }
  const state = useAccounts(
    config,
    () => labels.value,
    () => actions,
    undefined,
    handoff,
    () => locale.value,
  )
  // The page without a session, which follows, knows neither about the deletion nor about the new
  // password. The page of the return leaves at once, so nothing waits for a render.
  watch(
    () => state.message === labels.value.accepted,
    (accepted) => accepted && notify.success(labels.value.accepted),
    { flush: 'sync' },
  )
  watch(
    () => state.message === labels.value.success && !!state.snapshot && !state.snapshot.account,
    (signedOut) => signedOut && notify.success(t('security.signInAgain')),
    { flush: 'sync' },
  )
  function reviewDocuments(set?: string) {
    documentSet.value = set
  }
  return { state, labels, reviewDocuments }
}
export type AccountPanel = ReturnType<typeof useAccountPanel>
