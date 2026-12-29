// SPDX-License-Identifier: Elastic-2.0

// The sign-in and the account settings of the mock API: the operations of accounts-go below
// /v1/auth, with one person. `POST /__mock/provider?<change>` sets how the provider answers:
// refused, stranger or factor.
import { randomUUID } from 'node:crypto'
import type { IncomingMessage, ServerResponse } from 'node:http'
import { alex } from './data.ts'

const sessionCookie = 'cashflut_account'
const csrfCookie = 'cashflut_csrf'
export const csrfValue = 'mock-csrf'
export const mockPassword = 'correct horse battery'
export const mockCode = '123456'
const provider = { id: 'oidc', display_name: 'Example ID', kind: 'keycloak' }
const challenge = 'A'.repeat(43)
const recovery = ['mocka-00001', 'mockb-00002', 'mockc-00003']

const fresh = () => ({
  password: '',
  totp: false,
  setup: false,
  codes: recovery.length,
  linked: true,
  second: false,
  passkeys: [] as { id: string; created_at: string }[],
  name: alex.name as string | null,
  picture: null as { version: string; type: string; body: Buffer } | null,
  answer: 'ok',
  /** What was started at the provider, by the id of the attempt. */
  attempts: new Map<string, { kind: string; operation?: string }>(),
})
export const mailMode = () => account.answer === 'mail'
let verified = false
let pendingDeletion = false
let account = fresh()

export function resetAccount() {
  verified = false
  pendingDeletion = false
  account = fresh()
}
export function setProvider(answer: string) {
  account.answer = answer
}
export const displayName = () => account.name ?? ''

export const signedIn = (request: IncomingMessage) =>
  !!request.headers.cookie?.split('; ').includes(`${sessionCookie}=1`)
export const trusted = (request: IncomingMessage) => request.headers['x-csrf-token'] === csrfValue

function open(response: ServerResponse) {
  response.setHeader('Set-Cookie', [
    `${sessionCookie}=1; Path=/; HttpOnly; SameSite=Lax`,
    `${csrfCookie}=${csrfValue}; Path=/; SameSite=Lax`,
  ])
}
function close(response: ServerResponse) {
  response.setHeader('Set-Cookie', [
    `${sessionCookie}=; Path=/; Max-Age=0`,
    `${csrfCookie}=; Path=/; Max-Age=0`,
  ])
}

type Body = Record<string, unknown>

/** Answers an operation of the account. The path starts behind /v1/auth. */
export async function accounts(request: IncomingMessage, response: ServerResponse, path: string) {
  const chunks: Buffer[] = []
  for await (const chunk of request) chunks.push(chunk as Buffer)
  const raw = Buffer.concat(chunks)
  const json = request.headers['content-type']?.startsWith('application/json') && raw.length > 0
  const body: Body = json ? (JSON.parse(raw.toString()) as Body) : {}
  const call = `${request.method} ${path}`
  const host = `http://${request.headers.host}`

  const send = (status: number, value?: unknown) => {
    const type = status >= 400 ? 'application/problem+json' : 'application/json'
    response.writeHead(
      status,
      value === undefined ? {} : { 'Content-Type': type, 'Cache-Control': 'no-store' },
    )
    response.end(value === undefined ? undefined : JSON.stringify(value))
  }
  const refuse = (status: number, code: string) => send(status, { status, code, detail: code })
  const me = () => ({ id: alex.user_id, email: alex.email })
  const profile = () => ({
    account_id: alex.user_id,
    email: alex.email,
    display_name: account.name,
    picture_version: account.picture?.version ?? null,
  })
  const until = () => new Date(Date.now() + 300_000).toISOString()
  const login = () => {
    if (account.totp) return send(202, { challenge, expires_at: until() })
    open(response)
    return send(200, me())
  }
  const start = (kind: string) => {
    const id = `01970000-0000-7000-8000-${String(account.attempts.size + 1).padStart(12, '0')}`
    account.attempts.set(id, { kind, operation: body.operation as string | undefined })
    // The provider sends the browser to the callback, which leads on to the page of the app.
    return send(200, { authorization_url: `${host}/v1/auth/callback?state=x`, attempt_id: id })
  }
  /** A password or the answer of the provider. The recent sign-in is too old in the mock. */
  const proven = () => {
    const known =
      body.challenge === challenge || (!!account.password && body.current_password === account.password)
    if (!known) {
      if (body.current_password) refuse(401, 'unauthorized')
      else refuse(403, 'fresh_authentication_required')
      return false
    }
    if (account.totp && body.totp_code !== mockCode && !recovery.includes(String(body.recovery_code))) {
      refuse(401, 'unauthorized')
      return false
    }
    return true
  }

  if (call === 'GET /callback') {
    response.writeHead(303, { Location: '/account/return' })
    return response.end()
  }
  if (request.method !== 'GET' && request.headers.origin !== host) return refuse(403, 'forbidden')
  switch (call) {
    case 'POST /v1/email-confirmations/confirm':
      verified = true
      return send(204)
    case 'POST /v1/account-deletions/preview':
      return pendingDeletion ? send(200, { email: alex.email }) : refuse(400, 'invalid')
    case 'POST /v1/account-deletions/confirm':
      if (!pendingDeletion) return refuse(400, 'invalid')
      pendingDeletion = false
      return send(202, { status: 'accepted' })
    case 'GET /v1/sign-in-methods':
      return send(200, {
        password: true,
        passkey: true,
        signup_mode: 'closed',
        signup: false,
        email_sign_in: false,
        password_reset: false,
        providers: [provider],
      })
    case 'POST /v1/sessions':
      if (!account.password || body.password !== account.password || body.email !== alex.email)
        return refuse(401, 'unauthorized')
      return login()
    case 'POST /v1/sessions/complete':
      if (body.totp_code !== mockCode && !recovery.includes(String(body.recovery_code)))
        return refuse(401, 'unauthorized')
      open(response)
      return send(200, me())
    case 'POST /v1/sessions/oidc/start':
      return start('login')
    case 'POST /v1/sessions/passkeys/begin':
      return send(200, {
        publicKey: { challenge, rpId: 'localhost', userVerification: 'required', timeout: 5000 },
      })
    case 'POST /v1/sessions/passkeys/finish':
      if (!account.passkeys.some((key) => key.id === body.id)) return refuse(401, 'unauthorized')
      open(response)
      return send(200, me())
    case 'POST /v1/oidc/results': {
      const attempt = account.attempts.get(String(body.attempt_id))
      account.attempts.delete(String(body.attempt_id))
      if (!attempt) return refuse(410, 'oidc_stale')
      if (account.answer === 'refused') return refuse(403, 'oidc_refused')
      if (account.answer === 'stranger') return refuse(403, 'forbidden')
      if (attempt.kind === 'login') {
        if (!account.totp && account.answer !== 'factor') return login()
        return send(202, { kind: 'login', challenge, expires_at: until() })
      }
      if (!signedIn(request) || !trusted(request)) return refuse(410, 'oidc_stale')
      if (attempt.kind === 'link') {
        account.second = true
        return send(204)
      }
      return send(202, { ...attempt, challenge, expires_at: until() })
    }
  }

  if (!signedIn(request)) return refuse(401, 'unauthorized')
  if (request.method !== 'GET' && !trusted(request)) return refuse(403, 'forbidden')
  if (path.includes('/pictures/')) {
    if (!account.picture || !path.endsWith(account.picture.version)) return refuse(404, 'missing')
    response.writeHead(200, { 'Content-Type': account.picture.type, 'Cache-Control': 'private, no-cache' })
    return response.end(account.picture.body)
  }
  if (request.method === 'DELETE' && path.startsWith('/v1/accounts/current/passkeys/')) {
    if (!proven()) return
    account.passkeys = account.passkeys.filter((key) => !path.endsWith(encodeURIComponent(key.id)))
    return send(204)
  }
  switch (call) {
    case 'GET /v1/sessions/current':
      return send(200, me())
    case 'DELETE /v1/sessions/current':
      close(response)
      return send(204)
    case 'GET /v1/accounts/current/profile':
      return send(200, profile())
    case 'PUT /v1/accounts/current/profile':
      account.name = body.display_name as string | null
      return send(200, profile())
    case 'PUT /v1/accounts/current/profile/picture':
      account.picture = { version: randomUUID(), type: String(request.headers['content-type']), body: raw }
      return send(200, profile())
    case 'DELETE /v1/accounts/current/profile/picture':
      account.picture = null
      return send(200, profile())
    case 'GET /v1/accounts/current/sign-in-methods': {
      const identity = (subject: string, removable: boolean) => ({
        provider,
        subject,
        email: alex.email,
        removable,
      })
      return send(200, {
        password_set: !!account.password,
        totp_enabled: account.totp,
        recovery_codes_remaining: account.totp ? account.codes : 0,
        identities: {
          items: [
            ...(account.linked ? [identity('one', !!account.password || account.second)] : []),
            ...(account.second ? [identity('two', true)] : []),
          ],
          next_cursor: '',
        },
      })
    }
    case 'POST /v1/accounts/current/email-confirmation':
      return send(202, {})
    case 'GET /v1/accounts/current/deletion':
      return send(200, { pending: pendingDeletion, email_confirmation_required: verified })
    case 'DELETE /v1/accounts/current/deletion':
      pendingDeletion = false
      return send(204)
    case 'GET /v1/accounts/current/passkeys':
      return send(200, { items: account.passkeys, next_cursor: '' })
    case 'POST /v1/accounts/current/credential-changes/oidc/start':
      return start('credential')
    case 'POST /v1/accounts/current/deletion/oidc/start':
      return start('deletion')
    case 'POST /v1/accounts/current/totp-enrollments/confirm':
      if (!account.setup || body.totp_code !== mockCode) return refuse(401, 'unauthorized')
      account.totp = true
      return send(200, { recovery_codes: recovery })
    case 'POST /v1/accounts/current/passkeys/registration/finish':
      account.passkeys.push({ id: String(body.id), created_at: new Date().toISOString() })
      return send(204)
  }

  if (!proven()) return
  switch (call) {
    case 'POST /v1/accounts/current/password':
      account.password = String(body.new_password)
      close(response)
      return send(204)
    case 'POST /v1/accounts/current/oidc/start':
      return start('link')
    case 'POST /v1/accounts/current/oidc/unlink':
      if (body.subject === 'two') account.second = false
      else account.linked = false
      return send(204)
    case 'POST /v1/accounts/current/totp-enrollments':
      account.setup = true
      return send(200, {
        provisioning_uri: `otpauth://totp/Cashflut:${alex.email}?secret=JBSWY3DPEHPK3PXP&issuer=Cashflut`,
        expires_at: until(),
      })
    case 'POST /v1/accounts/current/totp/recovery-codes':
      return send(200, { recovery_codes: recovery })
    case 'POST /v1/accounts/current/totp/disable':
      account.totp = false
      return send(204)
    case 'POST /v1/accounts/current/passkeys/registration/begin':
      return send(200, {
        publicKey: {
          challenge,
          rp: { id: 'localhost', name: 'Cashflut' },
          user: { id: 'QUFBQQ', name: alex.email, displayName: alex.email },
          pubKeyCredParams: [{ type: 'public-key', alg: -7 }],
          authenticatorSelection: { residentKey: 'required', userVerification: 'required' },
          attestation: 'none',
        },
      })
    case 'POST /v1/accounts/current/deletion':
      if (verified) {
        pendingDeletion = true
        return send(202, { status: 'confirmation_pending' })
      }
      close(response)
      return send(202, { status: 'accepted' })
  }
  return refuse(404, 'missing')
}
