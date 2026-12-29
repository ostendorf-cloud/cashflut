// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { cookieValue, guardTarget } from '../app/utils/session-guard'
import { localProviderFetch, standIn } from '../app/utils/local-provider'

describe('guardTarget', () => {
  it.each([
    ['/de-DE/accounts', false, '/de-DE/sign-in'],
    ['/de-DE/sign-in', false, null],
    ['/de-DE/sign-in', true, '/de-DE'],
    ['/de-DE/accounts', true, null],
  ])('sends %s with a session %s to %s', (path, signedIn, target) => {
    expect(guardTarget(path, 'de-DE', signedIn)).toBe(target)
  })
})

it('reads one cookie by its whole name', () => {
  const cookies = '__Host-cashflut_csrf=a=b; cashflut_csrf=c'
  expect(cookieValue(cookies, 'cashflut_csrf')).toBe('c')
  expect(cookieValue(cookies, '__Host-cashflut_csrf')).toBe('a=b')
  expect(cookieValue(cookies, 'csrf')).toBeUndefined()
})

it('stands in only for a provider on this machine, and only on a local page without HTTPS', () => {
  expect(standIn('http://localhost:8090/authorize?state=x')).toBe('https://localhost:8090/authorize?state=x')
  expect(standIn('http://id.example.com/authorize')).toBeNull()
  expect(standIn('https://localhost/authorize')).toBeNull()
  expect(localProviderFetch(new URL('http://localhost:3000/en-US'))).toBeTypeOf('function')
  expect(localProviderFetch(new URL('https://app.example.com/en-US'))).toBeUndefined()
  expect(localProviderFetch(new URL('https://localhost/en-US'))).toBeUndefined()
})
