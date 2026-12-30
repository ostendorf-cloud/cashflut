// SPDX-License-Identifier: Elastic-2.0
import { accountPath, settingsPath } from '#ui/account-page'

export default defineNuxtRouteMiddleware((to) => {
  const locale = to.path.split('/')[1]
  if (to.path.replace(/\/$/, '') !== '/' + locale + settingsPath) return
  const card = to.hash.slice(1)
  const panel =
    card === 'account'
      ? 'profile'
      : ['profile', 'delete', 'export', 'password', 'passkeys', 'second-factor', 'linked-sign-ins'].includes(
            card,
          )
        ? card
        : undefined
  if (!panel && !['appearance', 'security'].includes(card) && (card || to.query.tab !== 'data')) return
  return navigateTo({ path: '/' + locale + accountPath, query: { panel } }, { replace: true })
})
