// SPDX-License-Identifier: Elastic-2.0

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createApiClient } from '@cashflut/api-client'
import { accountClient } from '#ui/accounts'
import { apiTransport, proofCookie, splitOrigin } from '../app/utils/api-transport'
import { inlinePicture } from '../app/utils/profile-picture'
import { SettingsError } from '../app/utils/runtime-settings'
import { cookieValue } from '../app/utils/session-guard'

const app = 'https://app.example.com'
const api = 'https://api.example.com'
const mount = '/v1/auth'

// Nuxt imports these by itself.
vi.stubGlobal('SettingsError', SettingsError)
vi.stubGlobal('cookieValue', cookieValue)

/** The cookies of one host, as a browser shows them to every tab of it. */
class Jar {
  readonly written: string[] = []
  private readonly values = new Map<string, string>()
  get cookie() {
    return [...this.values].map(([name, value]) => `${name}=${value}`).join('; ')
  }
  set cookie(line: string) {
    this.written.push(line)
    const [pair = '', ...attributes] = line.split('; ')
    const [name = '', value = ''] = pair.split('=')
    if (attributes.includes('Max-Age=0')) this.values.delete(name)
    else this.values.set(name, value)
  }
}

let jar: Jar
const proof = () => cookieValue(jar.cookie, proofCookie(app))
const answer = (value?: string, status = 200) =>
  Response.json({}, { status, headers: value === undefined ? {} : { 'X-CSRF-Token': value } })

type Sent = (url: string, init: RequestInit) => Promise<Response>
function network(reply: Sent) {
  const sent = vi.fn(async (input: string | Request, init: RequestInit) =>
    reply(typeof input === 'string' ? input : input.url, init),
  )
  vi.stubGlobal('fetch', sent)
  return sent
}

beforeEach(() => {
  jar = new Jar()
  vi.stubGlobal('document', jar)
  vi.stubGlobal('location', new URL(app))
})
afterEach(() => vi.restoreAllMocks())

describe('splitOrigin', () => {
  it.each([
    ['', app, false],
    [app, app, false],
    [api, app, true],
    ['http://localhost:8080', 'http://localhost:3000', true],
  ])('finds the API %s beside %s: %s', (url, origin, split) => {
    expect(splitOrigin(url, origin)).toBe(split)
  })
  it.each([api + '/prefix', api + '/?q=1', 'http://api.example.com', 'https://a@api.example.com'])(
    'refuses %s',
    (url) => expect(() => splitOrigin(url, app)).toThrow('api_url'),
  )
})

describe('the copy of the CSRF value', () => {
  const read = () => apiTransport(api, app, mount).send(new Request(api + '/v1/me'))

  it('comes back after a reload, follows a rotation and goes with the session', async () => {
    for (const value of ['first', 'second', '']) {
      network(async () => answer(value))
      await read()
      expect(proof()).toBe(value || undefined)
    }
    expect(jar.written[0]).toBe('__Host-cashflut_api_csrf=first; Path=/; SameSite=Strict; Secure')
    expect(jar.written.every((line) => !/domain|expires/i.test(line))).toBe(true)
  })

  it('stays when an answer names none or one that is no value', async () => {
    jar.cookie = `${proofCookie(app)}=kept`
    for (const value of [undefined, 'a; Domain=example.com', 'a b']) {
      network(async () => answer(value))
      await read()
      expect(proof()).toBe('kept')
    }
  })

  it('does not go back to the session before through a late answer', async () => {
    jar.cookie = `${proofCookie(app)}=ada`
    let finish = (_: Response) => {}
    network(() => new Promise((resolve) => (finish = resolve)))
    for (const [late, now] of [
      ['ada', 'grace'],
      ['', 'grace'],
    ] as const) {
      const waiting = read()
      // Another tab signs in as somebody else.
      jar.cookie = `${proofCookie(app)}=${now}`
      finish(answer(late))
      await waiting
      expect(proof()).toBe(now)
      jar.cookie = `${proofCookie(app)}=ada`
    }
  })

  it('leaves the cookie of an API on another port of the same host alone', async () => {
    const local = 'http://localhost:3000'
    vi.stubGlobal('location', new URL(local))
    jar.cookie = 'cashflut_csrf=original'
    network(async () => answer('copy'))
    await apiTransport('http://localhost:8080', local, mount).send(new Request('http://localhost:8080/v1/me'))
    expect(jar.cookie).toBe('cashflut_csrf=original; cashflut_api_csrf=copy')
    expect(jar.written.at(-1)).not.toContain('Secure')
  })
})

describe('the requests', () => {
  it('of both clients go to the API with the copy', async () => {
    jar.cookie = `${proofCookie(app)}=value`
    const sent = network(async (url) =>
      url.endsWith('/profile') ? Response.json({ account_id: 'a' }) : new Response(null, { status: 204 }),
    )
    const transport = apiTransport(api, app, mount)
    const client = createApiClient(api, {
      fetch: transport.send,
      csrfToken: () => cookieValue(document.cookie, transport.csrfCookie),
    })
    await client.DELETE('/v1/contracts/{id}', { params: { path: { id: 'x' } } })
    const accounts = accountClient({ mount, csrfCookie: transport.csrfCookie, fetch: transport.account })
    await accounts.PUT('/v1/accounts/current/profile', {
      params: { header: { Origin: app, 'X-CSRF-Token': '' } },
      body: { display_name: 'Ada' },
    })

    const [contract, profile] = sent.mock.calls
    expect((contract![0] as Request).url).toBe(api + '/v1/contracts/x')
    expect((contract![0] as Request).headers.get('X-CSRF-Token')).toBe('value')
    expect(profile![0]).toBe(api + '/v1/auth/v1/accounts/current/profile')
    expect(new Headers(profile![1].headers).get('X-CSRF-Token')).toBe('value')
    expect(new TextDecoder().decode(profile![1].body as ArrayBuffer)).toBe('{"display_name":"Ada"}')
    for (const [, init] of sent.mock.calls)
      expect(init).toMatchObject({ mode: 'cors', credentials: 'include', redirect: 'error' })
  })

  it('to any other address are refused before they leave', async () => {
    const sent = network(async () => answer())
    const transport = apiTransport(api, app, mount)
    for (const url of [app + '/v1/me', api + '/other', 'https://api.example.com.evil.example/v1/me'])
      await expect(transport.send(new Request(url))).rejects.toThrow(TypeError)
    for (const url of [api + '/v1/auth/v1/sessions', app + '/v1/authors', app + '/v1/me'])
      await expect(transport.account(new Request(url))).rejects.toThrow(TypeError)
    expect(sent).not.toHaveBeenCalled()
  })
})

describe('inlinePicture', () => {
  it('turns a JPEG into an address of its own and leaves out anything else', async () => {
    const bytes = new Uint8Array([0xff, 0xd8, 0xff, 0x00])
    expect(await inlinePicture(new Blob([bytes], { type: 'image/jpeg' }))).toBe(
      'data:image/jpeg;base64,/9j/AA==',
    )
    expect(await inlinePicture(new Blob([bytes], { type: 'image/svg+xml' }))).toBeUndefined()
    expect(
      await inlinePicture(new Blob([new Uint8Array(256 * 1024 + 1)], { type: 'image/jpeg' })),
    ).toBeUndefined()
    expect(await inlinePicture(undefined)).toBeUndefined()
  })
})
