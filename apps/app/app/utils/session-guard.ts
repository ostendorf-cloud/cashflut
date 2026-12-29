// SPDX-License-Identifier: Elastic-2.0

import { matchesProviderReturnPath } from '#ui/accounts'
/** The page that a sign-in provider leads back to. The server knows this address, so it has no language. */
export const returnPage = '/account/return'

/** The value of a cookie in `document.cookie`. */
export function cookieValue(cookies: string, name: string): string | undefined {
  const entry = cookies.split('; ').find((part) => part.startsWith(`${name}=`))
  return entry?.slice(name.length + 1)
}

/** Where a navigation goes, for a person with or without a session. Null lets it pass. */
export function guardTarget(path: string, locale: string, signedIn: boolean): string | null {
  const signIn = `/${locale}/sign-in`
  const onSignIn = /^\/[^/]+\/sign-in\/?$/.test(path)
  if (signedIn) return onSignIn ? `/${locale}` : null
  return onSignIn ? null : signIn
}

export function isAccountLanding(path: string) {
  return (
    matchesProviderReturnPath(path, returnPage) || /^\/(en-US|de-DE)\/account\/(verify|delete)\/?$/.test(path)
  )
}
