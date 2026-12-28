// SPDX-License-Identifier: Elastic-2.0

import type { Language } from '@cashflut/api-client'

/** Asks for the access of a depot connection and leaves for the page of Parqet. */
export function useDepotAccess() {
  const { locale, t } = useI18n()
  const notify = useNotify()
  const { authorizeDepot } = useMutations()

  async function start(id: string) {
    try {
      const { authorization_url } = await authorizeDepot.mutateAsync({ id, locale: locale.value as Language })
      const target = safeLink(authorization_url)
      if (target) window.location.assign(target)
      else notify.success(t('depots.setup.noAddress'))
    } catch (error) {
      notify.failure(error)
    }
  }

  return { start, busy: authorizeDepot.isLoading }
}
