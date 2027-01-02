// SPDX-License-Identifier: Elastic-2.0

import { checkAccountPlacement } from '@ostendorf-cloud/ui/scripts/layout.mjs'
import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type BrowserContext, type Page } from '@playwright/test'
import { csrfValue } from './mock-accounts'

/** The mock API itself, for what the tests change in it. The browser reaches it through the app. */
export const apiOrigin = process.env.E2E_API_URL ?? ''
export const appOrigin = process.env.E2E_APP_ORIGIN ?? ''

export function signIn(context: BrowserContext, url = appOrigin) {
  return context.addCookies([
    { name: 'cashflut_account', value: '1', url, httpOnly: true },
    { name: 'cashflut_csrf', value: csrfValue, url },
  ])
}

// Every test starts from the same data, and fails on a console error or an error of the page. A
// violation of the Content-Security-Policy is a console error too.
export const test = base.extend<{ mockOrigin: string; allowStatuses: number[]; allowErrors: string[] }>({
  // The mock API that the test resets. A project with servers of its own overrides it.
  mockOrigin: [apiOrigin, { option: true }],
  // The session call of a person who is not signed in answers 401. That is the normal case.
  allowStatuses: [[401], { option: true }],
  // Console errors that a test expects, by a part of their text.
  allowErrors: [[], { option: true }],
  page: async ({ page, request, mockOrigin, allowStatuses, allowErrors }, use) => {
    await request.post(`${mockOrigin}/__mock/reset`)
    const problems: string[] = []
    page.on('console', (message) => {
      if (message.type() !== 'error') return
      if (allowStatuses.some((status) => message.text().includes(`status of ${status}`))) return
      if (allowErrors.some((text) => message.text().includes(text))) return
      problems.push(message.text())
    })
    page.on('pageerror', (error) => problems.push(error.message))
    await use(page)
    expect(problems).toEqual([])
  },
})

export { expect }

/** The view has no finding of axe, in light and in dark. */
export async function expectAccessible(page: Page) {
  // The app sets the title after it renders.
  await expect(page).toHaveTitle(/.+/)
  if (
    await page
      .locator('[data-ui-account-page], [data-ui-settings-page], [data-layout-control~=user-menu]')
      .count()
  )
    await checkAccountPlacement(page)
  // Reduced motion removes the closing animation. When that happens before the animation starts, no
  // end event follows and the dialog stays over the page.
  await expect(page.locator(':is([role=dialog], [role=alertdialog])[data-state=closed]')).toHaveCount(0)
  for (const mode of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
    await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
    // A color that is half way through a transition is no color to measure.
    await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'])
      .analyze()
    expect(result.violations, `axe findings in ${mode} mode`).toEqual([])
  }
}

/** The page does not scroll sideways. */
export async function expectNoSidewaysScroll(page: Page) {
  // A button that still grows hides its final width. Skeletons and spinners move without an end.
  await page.waitForFunction(() =>
    document
      .getAnimations()
      .every((a) => a.playState !== 'running' || a.effect?.getComputedTiming().endTime === Infinity),
  )
  const width = await page.evaluate(() => document.documentElement.scrollWidth)
  expect(width).toBeLessThanOrEqual(page.viewportSize()!.width)
}
