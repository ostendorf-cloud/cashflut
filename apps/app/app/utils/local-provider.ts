// SPDX-License-Identifier: Elastic-2.0

// The UI library leads only to a provider with HTTPS. The one of the local environment is a stub
// on this machine without a certificate. On a page without HTTPS, its address passes the library
// as an https address, and the navigation there goes to the real one. An installation has HTTPS
// and never gets here.

const local = (url: URL) =>
  url.protocol === 'http:' && ['localhost', '127.0.0.1', '[::1]'].includes(url.hostname)

/** The https address that stands for the one of a local provider, or null for any other provider. */
export function standIn(address: string): string | null {
  const url = new URL(address)
  if (!local(url)) return null
  url.protocol = 'https:'
  return url.href
}

/** The `fetch` of the account parts on a local page without HTTPS, undefined on every other page. */
export function localProviderFetch(page: URL): ((request: Request) => Promise<Response>) | undefined {
  if (!local(page)) return undefined
  return async (request) => {
    const response = await fetch(request)
    if (!response.ok || !new URL(request.url).pathname.endsWith('/oidc/start')) return response
    const start = (await response.clone().json()) as { authorization_url: string }
    const secure = standIn(start.authorization_url)
    if (!secure) return response
    const { navigation } = window as unknown as { navigation: EventTarget }
    const redirect = (event: Event) => {
      const { destination } = event as Event & { destination: { url: string } }
      if (destination.url !== secure) return
      navigation.removeEventListener('navigate', redirect)
      event.preventDefault()
      queueMicrotask(() => location.assign(start.authorization_url))
    }
    navigation.addEventListener('navigate', redirect)
    return Response.json({ ...start, authorization_url: secure })
  }
}
