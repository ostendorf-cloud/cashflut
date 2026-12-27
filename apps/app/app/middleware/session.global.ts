// SPDX-License-Identifier: Elastic-2.0

import { preferredLocale } from '#ui/locale'

// `/` goes to the language of the person: the stored choice, then the browser. Without a session
// every page goes to the sign-in page of the active locale. When the API cannot be reached, a retry
// view replaces the page.
export default defineNuxtRouteMiddleware(async (to) => {
  const nuxtApp = useNuxtApp()
  // Before the settings are asked for, so that the page about a failed /config.json has the language
  // of the person too.
  if (to.path === '/') {
    const codes = nuxtApp.$i18n.locales.value.map((item) => item.code)
    const wanted = preferredLocale(codes, 'en-US')
    return navigateTo({ path: `/${wanted}`, query: to.query, hash: to.hash }, { replace: true })
  }
  // The settings failed to load. The error page of the app is already showing.
  if (!nuxtApp.$api) return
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
