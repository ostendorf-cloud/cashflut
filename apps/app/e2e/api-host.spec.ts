// SPDX-License-Identifier: Elastic-2.0

// The app and its API on two hosts of one site, each with HTTPS. Names of cookies are compared, never
// their values.
import type { Page } from '@playwright/test'
import { demoLogo } from './data'
import { apiOrigin, expect, test } from './fixtures'
import { secureApp } from './https'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const home = (page: Page) => page.getByRole('heading', { level: 2, name: 'Left until the end of the month' })
const menu = (page: Page) => page.getByRole('button', { name: /Alex|alex@/, includeHidden: true })

test('works with an API on a host of its own', async ({ request }) => {
  await request.post(`${apiOrigin}/__mock/reset`)
  await secureApp(async ({ page, app, api, visits }) => {
    const problems: string[] = []
    const watch = (tab: Page) => {
      tab.on('pageerror', (error) => problems.push(error.message))
      tab.on('console', (message) => {
        // The session call of a person who is not signed in answers 401.
        if (message.type() === 'error' && !message.text().includes('status of 401'))
          problems.push(message.text())
      })
    }
    watch(page)
    const names = async (url: string) => (await page.context().cookies(url)).map(({ name }) => name).sort()

    // The provider leads back to the API, and the API to the app.
    await page.goto('/en-US/sign-in')
    await button(page, 'Sign in with Example ID').click()
    await expect(home(page)).toBeVisible()
    expect(new URL(page.url()).origin).toBe(app)
    expect(await names(api)).toEqual(['__Host-cashflut_account', '__Host-cashflut_csrf'])
    expect(await names(app)).toEqual(['__Host-cashflut_api_csrf'])

    // A write after a reload, with a picture that the avatar accepts.
    await page.goto('/en-US/account?panel=profile')
    await page.reload()
    await page.getByLabel('Display name').fill('Alexandra')
    await button(page, 'Save name').click()
    await expect(menu(page)).toContainText('Alexandra')
    const jpeg = await page.evaluate(() => {
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = 64
      canvas.getContext('2d')!.fillRect(0, 0, 64, 64)
      return canvas.toDataURL('image/jpeg').split(',')[1]!
    })
    await page
      .locator('input[type=file]')
      .setInputFiles({ name: 'me.jpg', mimeType: 'image/jpeg', buffer: Buffer.from(jpeg, 'base64') })
    await button(page, 'Save picture').click()
    const picture = menu(page).locator('img')
    await expect(picture).toHaveAttribute('src', /^data:image\/jpeg;base64,/)
    await page.reload()
    await expect(picture).toHaveAttribute('src', /^data:image\/jpeg;base64,/)
    await expect.poll(() => picture.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)

    // An image of the API needs its session too.
    await page.goto('/en-US/accounts')
    const logo = page.locator(`img[src="${api}/v1/bank-logos/${demoLogo}/content"]`).first()
    await expect.poll(() => logo.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0)

    // A second tab has the copy as well, and hears of a change.
    const tab = await page.context().newPage()
    watch(tab)
    await tab.goto(`${app}/en-US/transactions`)
    await expect(tab.getByText('Flower Stall')).toHaveCount(0)
    await expect.poll(() => visits.filter(({ path }) => path === '/v1/events').length).toBeGreaterThan(1)
    await request.post(`${apiOrigin}/__mock/new-transaction`)
    await expect(tab.getByText('Flower Stall').first()).toBeVisible()
    await tab.goto(`${app}/en-US/account?panel=profile`)
    await button(tab, 'Remove picture').click()
    await expect(menu(tab).locator('img')).toHaveCount(0)

    await tab.goto(`${app}/en-US/settings#export`)
    const download = tab.waitForEvent('download')
    await button(tab, 'Download accounts (CSV)').click()
    expect((await download).suggestedFilename()).toBe('accounts.csv')

    await tab.goto(`${app}/en-US`)
    await menu(tab).click()
    await tab.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(tab).toHaveURL(`${app}/en-US/sign-in`)
    await expect.poll(() => names(app)).toEqual([])
    expect(await names(api)).toEqual([])
    expect(problems).toEqual([])

    // Nothing of the API went to the app, and the app never saw a session.
    const [appHost, apiHost] = [new URL(app).hostname, new URL(api).hostname]
    const toApp = visits.filter(({ host }) => host === appHost)
    const toApi = visits.filter(({ host }) => host === apiHost)
    expect(toApp.filter(({ path }) => path.startsWith('/v1/'))).toEqual([])
    expect(new Set(toApp.flatMap(({ cookies }) => cookies))).toEqual(new Set(['__Host-cashflut_api_csrf']))
    expect(toApi.some(({ method }) => method === 'OPTIONS')).toBe(true)
    const writes = toApi.filter(
      ({ method, path }) => !['GET', 'OPTIONS'].includes(method) && path.includes('/current/'),
    )
    expect(writes.length).toBeGreaterThan(2)
    expect(writes.every(({ proof, cookies }) => proof && cookies.includes('__Host-cashflut_account'))).toBe(
      true,
    )
  }, true)
})
