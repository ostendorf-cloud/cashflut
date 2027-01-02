// SPDX-License-Identifier: Elastic-2.0

// The sign-in and the settings of the own account, against the mock of accounts-go.
import type { Page } from '@playwright/test'
import {
  apiOrigin,
  appOrigin,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signIn,
  test,
} from './fixtures'
import { secureApp } from './https'
import { mockCode, mockPassword } from './mock-accounts'

const dialog = (page: Page) => page.getByRole('dialog').last()
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

/** Confirms a change with a sign-in at the provider. The page comes back with the dialog open. */
async function proveAtProvider(page: Page) {
  await dialog(page).getByRole('button', { name: 'Example ID' }).click()
  await expect(page).toHaveURL(/\/account\/return$/)
  await expect(dialog(page)).toBeVisible()
}

async function enter(page: Page, code: string) {
  await dialog(page).getByRole('textbox', { name: 'Code from the app' }).first().click()
  await page.keyboard.type(code)
}

async function setPassword(page: Page) {
  await page.goto('/en-US/account?panel=password')
  await button(page, 'Set password').click()
  await proveAtProvider(page)
  await dialog(page).getByLabel('New password').fill(mockPassword)
  await dialog(page).getByRole('button', { name: 'Set password' }).click()
  await expect(page).toHaveURL('/en-US/sign-in')
}

async function signInWithPassword(page: Page, password = mockPassword) {
  await page.getByLabel('Email').fill('alex@example.com')
  await page.getByLabel('Password').fill(password)
  await button(page, 'Sign in').click()
}

const home = (page: Page) => page.getByRole('heading', { level: 2, name: 'Left until the end of the month' })

test.describe('a sign-in at the provider', () => {
  test.use({ allowStatuses: [401, 403, 410] })

  for (const [answer, text] of [
    ['refused', 'The sign-in was canceled or refused.'],
    ['stranger', 'This email address is not allowed here'],
  ] as const) {
    test(`says that it was ${answer} and leads back`, async ({ page, request }) => {
      await request.post(`${apiOrigin}/__mock/provider?${answer}`)
      await page.goto('/en-US/sign-in')
      await button(page, 'Sign in with Example ID').click()
      await expect(page).toHaveURL('/account/return')
      await expect(page.getByRole('main').getByRole('status')).toContainText(text)
      await expectAccessible(page)
      await button(page, 'Try again').click()
      await expect(page).toHaveURL('/en-US/sign-in')
    })
  }

  test('shows progress for a pending provider result and redeems it once', async ({ page }) => {
    const gate = Promise.withResolvers<undefined>()
    let requests = 0
    await page.route('**/v1/oidc/results', async (route) => {
      requests++
      await gate.promise
      await route.continue()
    })
    await page.goto('/de-DE/sign-in')
    const pending = page.waitForRequest('**/v1/oidc/results')
    await button(page, 'Mit Example ID anmelden').click()
    await pending
    try {
      await expect(page.getByRole('main').getByRole('status')).toHaveText('Wird geladen')
    } finally {
      gate.resolve(undefined)
    }
    await expect(page).toHaveURL('/de-DE')
    expect(requests).toBe(1)
  })

  test('keeps the language on the page without one and asks for the second factor', async ({
    page,
    request,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await request.post(`${apiOrigin}/__mock/provider?factor`)
    let consumed = 0
    page.on('request', (request) => {
      if (request.url().endsWith('/v1/oidc/results')) consumed++
    })
    await page.goto('/de-DE/sign-in')
    await button(page, 'Mit Example ID anmelden').click()
    await expect(page).toHaveURL('/account/return')
    await expect(page.getByRole('main')).toContainText('Gib den Code aus deiner Authenticator-App ein')
    await expectAccessible(page)
    await expectNoSidewaysScroll(page)
    await page.getByRole('textbox').first().focus()
    await page.keyboard.type(mockCode)
    await button(page, 'Anmeldung bestätigen').click()
    await expect(page).toHaveURL('/de-DE')
    expect(consumed).toBe(1)
  })

  test('offers credentials and providers inline with one language control', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 740 })
    await page.goto('/en-US/sign-in')
    const email = page.getByLabel('Email')
    await expect(email).toBeVisible()
    await email.focus()
    await page.keyboard.press('Tab')
    await expect(page.getByLabel('Password')).toBeFocused()
    await expect(page.getByRole('button', { name: /^Language:/ })).toHaveCount(1)
    await expect(page.getByText('Forgot password?')).toHaveCount(0)
    await expect(dialog(page)).toHaveCount(0)
    await expect(button(page, 'Sign in with Example ID')).toBeEnabled()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
  })

  test('leads on when the page of the return is opened without a start', async ({ page }) => {
    await page.goto('/account/return')
    await expect(page).toHaveURL('/en-US/sign-in')
  })
})

test.describe('the own account', () => {
  test.use({ allowStatuses: [401, 403] })
  test.beforeEach(({ context }) => signIn(context))

  test('keeps a signed-in session on an empty directory return', async ({ page }) => {
    await page.goto('/account/return/')
    await expect(home(page)).toBeVisible()
  })

  test('sets a password after a proof and signs in with it', async ({ page }) => {
    await setPassword(page)
    await expect(page.getByText('Saved. Sign in again.')).toBeVisible()
    await signInWithPassword(page, 'another password')
    await expect(page.getByRole('main')).toContainText('The sign-in details or the code are wrong.')
    await page.getByLabel('Email').fill('alex@example.com')
    await page.getByLabel('Password').fill(mockPassword)
    await button(page, 'Sign in').click()
    await expect(home(page)).toBeVisible()
  })

  test('sets up an authenticator app and signs in with a recovery code', async ({ page }) => {
    await setPassword(page)
    await signInWithPassword(page)
    await expect(home(page)).toBeVisible()
    await page.goto('/en-US/account?panel=second-factor')
    await button(page, 'Set up authenticator app').click()
    await dialog(page).getByLabel('Confirm that it is you').selectOption({ label: 'Current password' })
    await dialog(page).getByLabel('Current password', { exact: true }).last().fill(mockPassword)
    await dialog(page).getByRole('button', { name: 'Set up authenticator app' }).click()
    await expect(page.getByRole('img', { name: 'QR code for the authenticator app' })).toBeVisible()
    await expect(dialog(page)).toContainText('JBSW Y3DP EHPK 3PXP')
    await expectAccessible(page)
    await enter(page, mockCode)
    await button(page, 'Confirm the app').click()
    await expect(dialog(page)).toContainText('mocka-00001')
    await expectAccessible(page)
    const file = page.waitForEvent('download')
    await button(page, 'Save as file').click()
    expect((await file).suggestedFilename()).toBe('recovery-codes.txt')
    await dialog(page).getByRole('button', { name: 'Close' }).first().click()
    await expect(page.getByText('Recovery codes left: 3')).toBeVisible()
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await signInWithPassword(page)
    await button(page, 'Recovery code').click()
    await page.getByLabel('Recovery code').fill('mocka-00001')

    await button(page, 'Confirm sign-in').click()
    await expect(home(page)).toBeVisible()
  })

  test('connects a second sign-in and disconnects it', async ({ page, request }) => {
    await page.goto('/en-US/account?panel=linked-sign-ins')
    const unlink = page.getByRole('button', { name: /^Disconnect/ })
    await expect(page.getByRole('button', { name: /^Connect/ })).toBeVisible()
    await expect(unlink).toHaveCount(0)
    await page.getByRole('button', { name: /^Connect/ }).click()
    await proveAtProvider(page)
    await dialog(page).getByRole('button', { name: 'Connect' }).click()
    await expect(page).toHaveURL('/en-US/account')
    await button(page, 'Sign-in provider').click()
    await expect(unlink).toHaveCount(2)

    await unlink.last().click()
    await request.post(`${apiOrigin}/__mock/provider?refused`)
    await dialog(page).getByRole('button', { name: 'Example ID' }).click()
    await expect(page).toHaveURL('/account/return')
    await button(page, 'Try again').click()
    await button(page, 'Sign-in provider').click()
    await expect(unlink).toHaveCount(2)

    await request.post(`${apiOrigin}/__mock/provider?ok`)
    await unlink.last().click()
    await proveAtProvider(page)
    await dialog(page).getByRole('button', { name: 'Disconnect' }).click()
    await expect(page).toHaveURL('/en-US/account')
    await button(page, 'Sign-in provider').click()
    await expect(page.getByRole('button', { name: /^Connect/ })).toBeVisible()
    await expect(unlink).toHaveCount(0)
  })

  test('changes the name and the picture, which the menu shows', async ({ page }) => {
    await page.goto('/en-US/account?panel=profile')
    await page.getByLabel('Display name').fill('Alexandra')
    await button(page, 'Save name').click()
    const menu = page.getByRole('button', { name: /Alex|alex@/, includeHidden: true })
    await expect(menu).toContainText('Alexandra')
    // The browser draws the picture that it uploads.
    const png = await page.evaluate(() => {
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 64
      canvas.getContext('2d')!.fillRect(0, 0, 64, 64)
      return canvas.toDataURL('image/png').split(',')[1]!
    })
    await page
      .locator('input[type=file]')
      .setInputFiles({ name: 'me.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') })
    await expect(page.getByLabel('Zoom')).toBeVisible()
    await expectAccessible(page)
    await button(page, 'Save picture').click()
    const picture = menu.locator('img')
    await expect(picture).toHaveAttribute('src', /\/v1\/auth\/v1\/accounts\/[\w-]+\/pictures\/[\w-]+$/)
    await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)
    await page.reload()
    await expect(picture).toBeVisible()
    await button(page, 'Remove picture').click()
    await expect(picture).toHaveCount(0)
    await button(page, 'Remove name').click()
    await expect(menu).toContainText('alex@example.com')
  })

  test('adds a passkey and signs in with it', async ({ page, context }) => {
    // A passkey needs a domain, and an address is none.
    const origin = appOrigin.replace('127.0.0.1', 'localhost')
    await signIn(context, origin)
    const devtools = await context.newCDPSession(page)
    await devtools.send('WebAuthn.enable')
    await devtools.send('WebAuthn.addVirtualAuthenticator', {
      options: {
        protocol: 'ctap2',
        transport: 'internal',
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
      },
    })
    await page.goto(`${origin}/en-US/account?panel=passkeys`)
    await button(page, 'Add passkey').click()
    await proveAtProvider(page)
    await dialog(page).getByRole('button', { name: 'Add passkey' }).click()
    await expect(page).toHaveURL(`${origin}/en-US/account`)
    await button(page, 'Passkeys').click()
    await expect(page.getByRole('button', { name: /^Remove passkey/ })).toBeVisible()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await button(page, 'Sign in with a passkey').click()
    await expect(home(page)).toBeVisible()
  })

  for (const locale of ['en-US', 'de-DE']) {
    test(`fits a phone in ${locale}`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 740 })
      await page.goto(`/${locale}/account`)
      await expect(page.getByRole('heading', { level: 2 }).first()).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
  }
})

test('has cookies that belong to the host alone with HTTPS, and signs out', async ({ request }) => {
  await request.post(`${apiOrigin}/__mock/reset`)
  await secureApp(async ({ page, app, visits }) => {
    await page.goto('/en-US/sign-in')
    await button(page, 'Sign in with Example ID').click()
    await expect(home(page)).toBeVisible()
    const cookies = await page.context().cookies(app)
    expect(cookies.map(({ name, secure, httpOnly }) => ({ name, secure, httpOnly }))).toEqual([
      { name: '__Host-cashflut_account', secure: true, httpOnly: true },
      { name: '__Host-cashflut_csrf', secure: true, httpOnly: false },
    ])
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page).toHaveURL('/en-US/sign-in')
    expect(await page.context().cookies(app)).toEqual([])
    // The API answers on the host of the app, without a question of the browser before a request.
    expect(visits.some(({ path }) => path === '/v1/me')).toBe(true)
    expect(new Set(visits.map(({ host }) => host))).toEqual(new Set([new URL(app).hostname]))
    expect(visits.filter(({ method }) => method === 'OPTIONS')).toEqual([])
  })
})

test('verifies the address and previews deletion without consuming the link', async ({
  page,
  context,
  request,
}) => {
  await signIn(context)
  await request.post(`${apiOrigin}/__mock/provider?mail`)
  await page.goto('/en-US/account?panel=delete')
  await button(page, 'Send verification link').click()
  await expect(page.getByText('Check your inbox, then refresh here.')).toBeVisible()
  const fragment = '#' + 'A'.repeat(43)
  async function checkAction(path: string, label: string) {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto(path + fragment)
    await expect(page).toHaveURL(path)
    await page.evaluate(() => (document.documentElement.style.fontSize = '200%'))
    const action = button(page, label)
    await expect(action).toBeVisible()
    await action.scrollIntoViewIfNeeded()
    await expect(action).toBeInViewport({ ratio: 1 })
    await expectNoSidewaysScroll(page)
  }
  await checkAction('/de-DE/account/verify', 'E-Mail-Adresse bestätigen')
  await checkAction('/en-US/account/verify', 'Verify email address')
  await page.setViewportSize({ width: 1280, height: 720 })
  await expect(page).toHaveURL('/en-US/account/verify')
  await button(page, 'Verify email address').click()
  await expect(page.getByText(/Address verified/)).toBeVisible()
  await page.goto('/en-US/account?panel=delete')
  await button(page, 'Delete account').click()
  await proveAtProvider(page)
  await dialog(page).getByRole('button', { name: 'Send link' }).click()
  await expect(dialog(page)).toBeHidden()
  await page.goto('/en-US/account?panel=delete')
  await expect(button(page, 'Withdraw request')).toBeVisible()
  await context.clearCookies()
  await checkAction('/de-DE/account/delete', 'Konto endgültig löschen')
  await expect(page).toHaveURL('/de-DE/account/delete')
  await expect(page.getByText('alex@example.com')).toBeVisible()
  await checkAction('/en-US/account/delete', 'Delete account for good')
  await button(page, 'Delete account for good').click()
  await expect(page.getByText('Your account is closed.')).toBeVisible()
})

for (const kind of ['oidc', 'unknown']) {
  test(`shows the neutral key for ${kind}`, async ({ page }) => {
    await page.route('**/v1/auth/v1/sign-in-methods', async (route) => {
      const response = await route.fetch()
      const json = await response.json()
      json.providers[0].kind = kind
      await route.fulfill({ response, json })
    })
    await page.goto('/en-US/sign-in')
    const provider = button(page, 'Sign in with Example ID')
    await expect(provider.locator('svg')).toBeVisible()
    await expect(provider.locator('img')).toHaveCount(0)
  })
}

test.describe('account deletion errors', () => {
  test.use({ allowStatuses: [401, 410, 503] })
  test('retries verification after a temporary failure', async ({ page }) => {
    await page.route('**/email-confirmations/confirm', (route) => route.fulfill({ status: 503, json: {} }), {
      times: 1,
    })
    await page.goto('/en-US/account/verify#' + 'A'.repeat(43))
    await button(page, 'Verify email address').click()
    await expect(page.getByText('The request failed. Try again.')).toBeVisible()
    await button(page, 'Try again').click()
    await expect(page.getByText(/Address verified/)).toBeVisible()
  })
  test('discards an expired verification link', async ({ page }) => {
    await page.route('**/email-confirmations/confirm', (route) => route.fulfill({ status: 410, json: {} }))
    await page.goto('/en-US/account/verify#' + 'A'.repeat(43))
    await button(page, 'Verify email address').click()
    await expect(page.getByText(/This link is invalid or expired/)).toBeVisible()
    await expect(button(page, 'Try again')).toHaveCount(0)
  })
  test('retries a failed count before offering deletion', async ({ page, context }) => {
    await signIn(context)
    await page.route('**/tax-mark-counts*', (route) => route.fulfill({ status: 503, json: {} }))
    await page.goto('/en-US/account?panel=delete')
    await expect(page.getByText(/could not count the tax marks/)).toBeVisible()
    await expect(button(page, 'Delete account')).toHaveCount(0)
    await page.unroute('**/tax-mark-counts*')
    await button(page, 'Try again').click()
    await expect(button(page, 'Delete account')).toBeVisible()
  })
})

for (const colorScheme of ['light', 'dark'] as const) {
  test('opens each account panel by keyboard on a phone in ' + colorScheme, async ({ page, context }) => {
    await signIn(context)
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto('/en-US')
    await button(page, 'Toggle the sidebar').press('Enter')
    await dialog(page).getByRole('button', { name: /^Alex/ }).press('Enter')
    await expect(page.getByRole('menuitem')).toHaveText(['Your account', 'Settings', 'Sign out'])
    await page.getByRole('menuitem', { name: 'Your account' }).press('Enter')
    await expect(page).toHaveURL('/en-US/account')
    for (const name of [
      'Profile',
      'Passkeys',
      'Password',
      'Authenticator app',
      'Sign-in provider',
      'Export data',
      'Review account deletion',
    ]) {
      await button(page, name).press('Enter')
      await expect(dialog(page)).toBeVisible()
      await expect(page).toHaveURL(/panel=/)
      await page.goBack()
      await expect(page.getByRole('dialog')).toHaveCount(0)
    }
  })
}
