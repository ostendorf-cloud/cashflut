// SPDX-License-Identifier: Elastic-2.0

// HTTPS in front of the app, as an ingress gives it, for what a browser does only there: cookies with
// the prefix __Host-, and an API on a host of its own beside the app.
import { execFileSync } from 'node:child_process'
import { createHash, X509Certificate } from 'node:crypto'
import { request, type IncomingMessage, type ServerResponse } from 'node:http'
import { createServer } from 'node:https'
import type { AddressInfo } from 'node:net'
import { chromium, type Page } from '@playwright/test'
import { apiOrigin, appOrigin } from './fixtures'

const appHost = 'app.cashflut.test'
const apiHost = 'api.cashflut.test'

/** What a host got from the browser: names only, no value of a cookie or a proof. */
export interface Visit {
  host: string
  method: string
  path: string
  cookies: string[]
  proof: boolean
}
export interface Site {
  page: Page
  app: string
  api: string
  visits: Visit[]
}

/** The header that shows the CSRF value to the app, as internal/httpserver/cors.go sets it. */
function proofOf(incoming: IncomingMessage, answer: IncomingMessage): string {
  const name = '__Host-cashflut_csrf='
  const set = answer.headers['set-cookie']?.find((cookie) => cookie.startsWith(name))
  const value = set ? set.split(';')[0] : incoming.headers.cookie?.split('; ').find((c) => c.startsWith(name))
  return answer.statusCode === 401 && !set ? '' : (value?.slice(name.length) ?? '')
}

/** Refuses what the server refuses, and answers a preflight. Returns whether the request goes on. */
function crossOrigin(incoming: IncomingMessage, outgoing: ServerResponse, app: string): boolean {
  const { origin } = incoming.headers
  if (origin === undefined) {
    if (incoming.method === 'GET') return true
    outgoing.writeHead(403).end()
    return false
  }
  if (origin !== app) {
    outgoing.writeHead(403).end()
    return false
  }
  outgoing.setHeader('Vary', 'Origin')
  outgoing.setHeader('Access-Control-Allow-Origin', app)
  outgoing.setHeader('Access-Control-Allow-Credentials', 'true')
  outgoing.setHeader('Access-Control-Expose-Headers', 'X-CSRF-Token')
  if (incoming.method !== 'OPTIONS') return true
  outgoing.writeHead(204, {
    'Access-Control-Allow-Methods': 'GET, POST, PUT, PATCH, DELETE',
    'Access-Control-Allow-Headers': 'Content-Type, X-CSRF-Token, X-Document-Set',
  })
  outgoing.end()
  return false
}

/**
 * Runs a test in a browser that trusts only the key of this server, which lives as long as the test.
 * With `split`, the API has a host of its own, and the host of the app has no API.
 */
export async function secureApp(run: (site: Site) => Promise<void>, split = false) {
  const pem = execFileSync(
    'openssl',
    [
      ...['req', '-new', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-nodes'],
      ...['-subj', '/CN=localhost', '-addext', `subjectAltName=DNS:${appHost},DNS:${apiHost}`],
      ...['-days', '1', '-keyout', '-', '-out', '-'],
    ],
    { stdio: ['ignore', 'pipe', 'ignore'] },
  )
  const key = new X509Certificate(pem).publicKey.export({ type: 'spki', format: 'der' })
  const pin = createHash('sha256').update(key).digest('base64')
  const visits: Visit[] = []
  let app = ''
  let api = ''
  const server = createServer({ key: pem, cert: pem }, (incoming, outgoing) => {
    const path = incoming.url!
    const toApi = path.startsWith('/v1/')
    visits.push({
      host: incoming.headers.host!.split(':')[0]!,
      method: incoming.method!,
      path: path.split('?')[0]!,
      cookies: (incoming.headers.cookie ?? '')
        .split('; ')
        .filter(Boolean)
        .map((cookie) => cookie.split('=')[0]!),
      proof: !!incoming.headers['x-csrf-token'],
    })
    const host = `https://${incoming.headers.host}`
    if (host !== app && host !== api) return void outgoing.writeHead(421).end()
    if (split && toApi !== (host === api)) return void outgoing.writeHead(404).end()
    if (path === '/config.json') return void outgoing.end(JSON.stringify({ api_url: split ? api : '' }))
    if (split && toApi) {
      if (!crossOrigin(incoming, outgoing, app)) return
    } else if (incoming.headers.origin && incoming.headers.origin !== app)
      return void outgoing.writeHead(403).end()
    const headers = {
      ...incoming.headers,
      host: new URL(appOrigin).host,
      origin: appOrigin,
      cookie: incoming.headers.cookie?.replaceAll('__Host-', '') ?? '',
    }
    const target = (split && toApi ? apiOrigin : appOrigin) + path
    const upstream = request(target, { method: incoming.method, headers }, (answer) => {
      const cookies = answer.headers['set-cookie']
      if (cookies) answer.headers['set-cookie'] = cookies.map((value) => `__Host-${value}; Secure`)
      if (split && toApi) {
        if (incoming.headers.origin) outgoing.setHeader('X-CSRF-Token', proofOf(incoming, answer))
        // The server leads from its callback to the web app.
        if (answer.headers.location?.startsWith('/')) answer.headers.location = app + answer.headers.location
      }
      // static-server allows the API of its settings in the policy.
      const policy = answer.headers['content-security-policy']
      if (split && policy)
        answer.headers['content-security-policy'] = String(policy)
          .replace("img-src 'self' data:", `img-src 'self' data: ${api}`)
          .replace("connect-src 'self'", `connect-src 'self' ${api}`)
      if (!path.endsWith('/oidc/start')) {
        outgoing.writeHead(answer.statusCode ?? 502, answer.headers)
        answer.pipe(outgoing)
        return
      }
      // The provider of the mock is a page of the API.
      let text = ''
      answer.on('data', (chunk) => (text += chunk))
      answer.on('end', () => outgoing.writeHead(answer.statusCode!).end(text.replace(appOrigin, api)))
    })
    upstream.on('error', () => outgoing.destroy())
    outgoing.on('close', () => upstream.destroy())
    incoming.pipe(upstream)
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const { port } = server.address() as AddressInfo
  app = `https://${appHost}:${port}`
  api = split ? `https://${apiHost}:${port}` : app
  const browser = await chromium.launch({
    args: [
      `--host-resolver-rules=MAP *.cashflut.test 127.0.0.1`,
      `--ignore-certificate-errors-spki-list=${pin}`,
    ],
  })
  try {
    const context = await browser.newContext({ baseURL: app, locale: 'en-US' })
    // A step that finds nothing names itself before the time of the test is over.
    context.setDefaultTimeout(10_000)
    const page = await context.newPage()
    await run({ page, app, api, visits })
  } finally {
    await browser.close()
    server.closeAllConnections()
    server.close()
  }
}
