// SPDX-License-Identifier: Elastic-2.0

import { createApiClient } from '@cashflut/api-client'
import type { AccountConfig } from '#ui/accounts'

// Loads /config.json before the app starts and builds the API client from it.
export default defineNuxtPlugin({
  name: 'cashflut-settings',
  async setup(nuxtApp) {
    let settings: RuntimeSettings
    try {
      settings = await loadSettings(fetch, useRuntimeConfig().app.baseURL)
      // The cookies of the sign-in belong to one host, so the API has to answer on the one of the app.
      if (new URL(settings.api_url).origin !== location.origin)
        throw new SettingsError('api_url in config.json must have the origin of the app')
    } catch (error) {
      throw createError({
        fatal: true,
        statusCode: 500,
        statusMessage: 'settings',
        message: error instanceof Error ? error.message : String(error),
      })
    }
    // A session that ended while the app was open leads to the sign-in page. The first question for
    // the session is answered by the route middleware.
    const onUnauthenticated = () => {
      void nuxtApp.runWithContext(() => {
        const session = useSessionStore()
        if (!session.me) return
        session.clear()
        const locale = (nuxtApp.$i18n as { locale: { value: string } }).locale.value
        void navigateTo(`/${locale}/sign-in`)
      })
    }
    const accounts: AccountConfig = {
      mount: '/v1/auth',
      csrfCookie: location.protocol === 'https:' ? '__Host-cashflut_csrf' : 'cashflut_csrf',
      providerReturnPath: returnPage,
      fetch: localProviderFetch(new URL(location.href)),
    }
    const api = createApiClient(settings.api_url, {
      csrfToken: () => cookieValue(document.cookie, accounts.csrfCookie),
      onUnauthenticated,
    })
    return { provide: { settings, api, accounts } }
  },
})
