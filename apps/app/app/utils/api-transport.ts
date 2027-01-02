// SPDX-License-Identifier: Elastic-2.0

// How the app reaches an API on a host of its own. The browser keeps the cookies of the API there,
// where the app cannot read them, so the API shows the CSRF value in a response header and the app
// keeps a copy on its own host. The API still checks the origin and its own cookies.

const proofHeader = 'X-CSRF-Token'

/** Whether the API of the settings is on another origin. Empty means the origin of the app. */
export function splitOrigin(api: string, app: string): boolean {
  if (!api || new URL(api).origin === app) return false
  const url = new URL(api)
  if (url.href !== url.origin + '/') throw new SettingsError('api_url in config.json must have no path')
  if (url.protocol !== new URL(app).protocol)
    throw new SettingsError('api_url in config.json needs the scheme of the app')
  return true
}

/**
 * The cookie with the copy. Its name differs from the one of the API, because a browser sends the
 * cookies of a host to all its ports, and the copy must not take the place of the original.
 */
export function proofCookie(app: string): string {
  return app.startsWith('https:') ? '__Host-cashflut_api_csrf' : 'cashflut_api_csrf'
}

/** Sends the requests of both clients to the API, and no other request. */
export function apiTransport(api: string, app: string, mount: string) {
  const cookie = proofCookie(app)
  const kept = () => cookieValue(document.cookie, cookie)

  function keep(value: string) {
    // A session cookie: every tab reads it, and the next read of the session brings it back.
    const secure = app.startsWith('https:') ? '; Secure' : ''
    document.cookie = `${cookie}=${value}; Path=/; SameSite=Strict${secure}${value ? '' : '; Max-Age=0'}`
  }

  async function dispatch(url: string, input: RequestInfo | URL, init: RequestInit) {
    const target = new URL(url)
    if (target.origin !== api || !target.pathname.startsWith('/v1/'))
      throw new TypeError('This is no address of the API')
    const before = kept()
    const response = await fetch(input, { ...init, mode: 'cors', credentials: 'include', redirect: 'error' })
    const value = response.headers.get(proofHeader)
    // Another tab can sign in or out while a request waits. Its late answer must not bring back the
    // value of the session before.
    if (value !== null && /^[\w-]*$/.test(value) && value !== (before ?? '') && before === kept()) keep(value)
    return response
  }

  return {
    csrfCookie: cookie,
    /** For the client of the contract, which already names the API. */
    send: ((input: Request) => dispatch(input.url, input, {})) as typeof fetch,
    /** For the client of the UI library, which accepts only an address of the app. */
    async account(request: Request): Promise<Response> {
      const url = new URL(request.url)
      if (url.origin !== app || !url.pathname.startsWith(mount + '/'))
        throw new TypeError('This is no address of the account')
      // A stream as a body needs HTTP/2, and not every browser has Request.body.
      const body = await request.arrayBuffer()
      const target = api + url.pathname + url.search
      return dispatch(target, target, {
        method: request.method,
        headers: request.headers,
        body: body.byteLength ? body : undefined,
        signal: request.signal,
        cache: 'no-store',
      })
    },
  }
}
