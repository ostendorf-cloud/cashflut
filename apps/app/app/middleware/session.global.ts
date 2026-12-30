// SPDX-License-Identifier: Elastic-2.0

import { preferredLocale } from '#ui/locale'

// `/` goes to the language of the person: the stored choice, then the browser. Without a session
// every page goes to the sign-in page of the active locale. When the API cannot be reached, a retry
// view replaces the page.
export default defineNuxtRouteMiddleware(async (to, from) => {
  const nuxtApp = useNuxtApp()
  // Before the settings are asked for, so that the page about a failed /config.json has the language
  // of the person too.
  const legacy = to.path.match(/^\/(?:(en-US|de-DE)\/)?bank-access\/?$/)
  if (to.path === '/' || legacy) {
    const codes = nuxtApp.$i18n.locales.value.map((item) => item.code)
    const wanted = legacy?.[1] ?? preferredLocale(codes, 'en-US')
    return navigateTo(
      { path: legacy ? `/${wanted}/connections` : `/${wanted}`, query: to.query, hash: to.hash },
      { replace: true },
    )
  }
  // The settings failed to load, and the error page is showing. Nuxt removes it after a navigation
  // that succeeds, for example the one of a language switch. The first navigation, which comes from
  // `/`, has to succeed, so that the page gets the language of the person.
  if (!nuxtApp.$api) return from.path === '/' ? undefined : abortNavigation()
  // It ends the sign-in, with or without a session, and then leads on.
  if (isAccountLanding(to.path)) return
  const session = useSessionStore()
  let signedIn: boolean
  try {
    signedIn = (await session.load()) !== null
  } catch {
    throw createError({ fatal: true, statusCode: 503, statusMessage: 'unreachable' })
  }
  const locale = to.path.split('/')[1] ?? 'en-US'
  const target = guardTarget(to.path, locale, signedIn)
  if (target) return navigateTo(target)
})
