// SPDX-License-Identifier: Elastic-2.0

// An origin with HTTPS in front of the app, as an ingress gives it, for what a browser does only
// there: cookies with the prefix __Host-.
import { execFileSync } from 'node:child_process'
import { createHash, X509Certificate } from 'node:crypto'
import { request } from 'node:http'
import { createServer } from 'node:https'
import type { AddressInfo } from 'node:net'
import { chromium, type Page } from '@playwright/test'
import { appOrigin } from './fixtures'

/** Runs a test in a browser that trusts only the key of this server, which lives as long as the test. */
export async function secureApp(run: (page: Page, origin: string) => Promise<void>) {
  const pem = execFileSync(
    'openssl',
    [
      ...['req', '-new', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1', '-nodes'],
      ...['-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost', '-days', '1'],
      ...['-keyout', '-', '-out', '-'],
    ],
    { stdio: ['ignore', 'pipe', 'ignore'] },
  )
  const key = new X509Certificate(pem).publicKey.export({ type: 'spki', format: 'der' })
  const pin = createHash('sha256').update(key).digest('base64')
  const server = createServer({ key: pem, cert: pem }, (incoming, outgoing) => {
    const origin = `https://${incoming.headers.host}`
    if (incoming.url === '/config.json') return void outgoing.end(JSON.stringify({ api_url: origin }))
    if (incoming.headers.origin && incoming.headers.origin !== origin)
      return void outgoing.writeHead(403).end()
    const headers = {
      ...incoming.headers,
      host: new URL(appOrigin).host,
      origin: appOrigin,
      cookie: incoming.headers.cookie?.replaceAll('__Host-', '') ?? '',
    }
    const upstream = request(appOrigin + incoming.url, { method: incoming.method, headers }, (answer) => {
      const cookies = answer.headers['set-cookie']
      if (cookies) answer.headers['set-cookie'] = cookies.map((value) => `__Host-${value}; Secure`)
      if (!incoming.url!.endsWith('/oidc/start')) {
        outgoing.writeHead(answer.statusCode ?? 502, answer.headers)
        answer.pipe(outgoing)
        return
      }
      // The provider of the mock is a page of this origin.
      let text = ''
      answer.on('data', (chunk) => (text += chunk))
      answer.on('end', () => outgoing.writeHead(answer.statusCode!).end(text.replace(appOrigin, origin)))
    })
    upstream.on('error', () => outgoing.destroy())
    outgoing.on('close', () => upstream.destroy())
    incoming.pipe(upstream)
  })
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve))
  const origin = `https://localhost:${(server.address() as AddressInfo).port}`
  const browser = await chromium.launch({ args: [`--ignore-certificate-errors-spki-list=${pin}`] })
  try {
    await run(await browser.newPage({ baseURL: origin, locale: 'en-US' }), origin)
  } finally {
    await browser.close()
    server.closeAllConnections()
    server.close()
  }
}
