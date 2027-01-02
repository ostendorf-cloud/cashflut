// SPDX-License-Identifier: Elastic-2.0

import { expect, test } from '@playwright/test'

test('Stub returns through the directory redirect and keeps the session', async ({ page }) => {
  // The API of the image has an origin of its own, so no request of the app stays on this one.
  const calls: string[] = []
  page.on('request', (sent) => {
    const url = new URL(sent.url())
    if (url.pathname.startsWith('/v1/')) calls.push(url.origin)
  })
  await page.goto('/en-US/sign-in')
  const redirect = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return (
      url.pathname === '/account/return' &&
      response.status() >= 300 &&
      response.status() < 400 &&
      new URL(response.headers().location ?? '', url).pathname === '/account/return/'
    )
  })
  await page.getByRole('button', { name: 'Sign in with Stub' }).click()
  await redirect
  const overview = page.getByRole('heading', { level: 1, name: 'Overview' })
  await expect(overview).toBeVisible()
  await page.reload()
  await expect(overview).toBeVisible()
  // A write needs the copy of the CSRF value on the host of the app.
  await page.getByRole('button', { name: /^Local User/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/en-US\/sign-in\/?$/)
  expect(new Set(calls)).toEqual(new Set(['http://localhost:8080']))
})

for (const slash of ['', '/']) {
  test(`returns safely without a handoff at /account/return${slash}`, async ({ page }) => {
    await page.goto('/account/return' + slash)
    await expect(page.getByRole('button', { name: 'Sign in with Stub' })).toBeVisible()
    await expect(page).toHaveURL(/\/en-US\/sign-in\/?$/)
  })

  for (const [locale, verify, remove] of [
    ['en-US', 'Verify email address', 'Delete account for good'],
    ['de-DE', 'E-Mail-Adresse bestätigen', 'Konto endgültig löschen'],
  ] as const) {
    for (const action of ['verify', 'delete']) {
      const path = `/${locale}/account/${action}${slash}`
      test(`requires confirmation at ${path}`, async ({ page }) => {
        let submitted = false
        await page.route('**/v1/auth/v1/**/confirm', (route) => {
          submitted = true
          return route.fulfill({ status: 400 })
        })
        // A synthetic fragment has no pending deletion in the database.
        await page.route('**/v1/auth/v1/account-deletions/preview', (route) =>
          route.fulfill({ json: { email: 'demo@example.invalid' } }),
        )
        await page.goto(path + '#' + 'A'.repeat(43))
        await expect(page.getByRole('button', { name: action === 'verify' ? verify : remove })).toBeEnabled()
        expect(new URL(page.url()).hash.length).toBe(0)
        expect(submitted).toBe(false)
      })
    }
  }
}
