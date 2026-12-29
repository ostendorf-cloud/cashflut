// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { cookieValue, guardTarget, isAccountLanding } from '../app/utils/session-guard'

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

describe('account landings before session lookup', () => {
  it.each([
    '/account/return',
    '/en-US/account/verify',
    '/de-DE/account/verify',
    '/en-US/account/delete',
    '/de-DE/account/delete',
  ])('allows both spellings of %s', (path) => {
    expect(isAccountLanding(path)).toBe(true)
    expect(isAccountLanding(path + '/')).toBe(true)
    expect(isAccountLanding(path + '//')).toBe(false)
    expect(isAccountLanding(path + '/extra')).toBe(false)
  })
  it.each(['/fr-FR/account/delete', '/account/verify', '/de-DE/account/return', '/en-US/accounts'])(
    'keeps %s protected',
    (path) => {
      expect(isAccountLanding(path)).toBe(false)
    },
  )
})
