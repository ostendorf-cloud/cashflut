// SPDX-License-Identifier: Elastic-2.0

import { readFile } from 'node:fs/promises'
import { alex, id as sampleId, brokenLogo, householdSpace, categoryId, personalSpace } from './data'
import type { APIRequestContext, Locator, Page, Route } from '@playwright/test'
import {
  apiOrigin,
  appOrigin,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signIn,
  test,
} from './fixtures'
import { csrfValue } from './mock-accounts'

const joint = '01970000-0000-7000-8000-000000000103'
const savings = '01970000-0000-7000-8000-000000000102'

const mock = (request: APIRequestContext, action: string) => request.post(`${apiOrigin}/__mock/${action}`)
const sent = async (request: APIRequestContext) => (await request.get(`${apiOrigin}/__mock/sent`)).json()

/** No number in the visible text stands on two lines. Text only a screen reader gets is left out. */
async function expectWholeNumbers(page: Page) {
  const broken = await page.getByRole('main').evaluate((main) => {
    const found: string[] = []
    const unseen = (element: Element | null): boolean => {
      if (!element || element === main) return false
      // A closed section is not rendered, and a text for screen readers is cut to one pixel.
      if (!element.checkVisibility({ visibilityProperty: true })) return true
      const clipped = getComputedStyle(element).overflow === 'hidden' && element.clientWidth <= 1
      return clipped || unseen(element.parentElement)
    }
    const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      for (const match of node.textContent!.matchAll(/\d[\d.,]*\d/g)) {
        const range = document.createRange()
        range.setStart(node, match.index)
        range.setEnd(node, match.index + match[0].length)
        const lines = new Set([...range.getClientRects()].map((rect) => Math.round(rect.top)))
        if (lines.size > 1 && !unseen(node.parentElement)) found.push(match[0])
      }
    }
    return found
  })
  expect(broken, 'numbers on two lines').toEqual([])
}

async function expectVersion(page: Page, locale: string) {
  const name = locale === 'de-DE' ? 'Rechtliches' : 'Legal'
  const row = page.getByRole('navigation', { name, exact: true })
  const value = process.env.VERSION?.trim() || 'dev'
  const release = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)
  const visible = row.getByText(release ? `v${value}` : value, { exact: true }).filter({ visible: true })
  await expect(visible).toBeVisible()
  const link = row.getByRole('link').filter({ hasText: value })
  if (release) {
    await expect(link).toHaveAttribute(
      'href',
      `https://github.com/ostendorf-cloud/cashflut/releases/tag/v${value}`,
    )
    // Keep a full touch target when the version wraps below the other links.
    expect((await link.boundingBox())?.height).toBeGreaterThanOrEqual(24)
    await expect(link).toHaveAccessibleName(
      `${locale === 'de-DE' ? 'Änderungen in' : 'Release notes for'} Cashflut ${value}`,
    )
  } else {
    await expect(link).toHaveCount(0)
  }
}

test.describe('sign-in', () => {
  for (const [locale, button] of [
    ['en-US', 'Sign in with Example ID'],
    ['de-DE', 'Mit Example ID anmelden'],
  ] as const) {
    test(`leads to the provider and back in ${locale}`, async ({ page }) => {
      await page.goto(`/${locale}/accounts/${joint}`)
      await expect(page).toHaveURL(`/${locale}/sign-in`)
      await expect(page.getByRole('main').getByText('Cashflut', { exact: true })).toBeVisible()
      await expect(page).toHaveTitle(/ - Cashflut$/)
      await expectVersion(page, locale)
      const link = page.getByRole('button', { name: button })
      await expect(link).toBeEnabled()
      await expect(link.locator('img')).toHaveJSProperty('complete', true)
      await expectAccessible(page)
      await link.click()
      await expect(page).toHaveURL(`/${locale}`)
      await expect(page.getByRole('complementary').getByText('Cashflut', { exact: true })).toBeVisible()
      await expect(page).toHaveTitle(/ - Cashflut$/)
      await expect(
        page.getByRole('heading', {
          level: 2,
          name: locale === 'en-US' ? 'Left until the end of the month' : 'Noch übrig bis zum Monatsende',
        }),
      ).toBeVisible()
      await expectVersion(page, locale)
    })

    test(`keeps the version without legal URLs in ${locale}`, async ({ page, context }) => {
      await page.route('**/config.json', (route) => route.fulfill({ json: { api_url: appOrigin } }))
      await page.goto(`/${locale}/sign-in`)
      await expectVersion(page, locale)
      await signIn(context)
      await page.goto(`/${locale}/accounts`)
      await expect(
        page.getByRole('heading', {
          level: 2,
          name: locale === 'de-DE' ? 'Tägliche Konten' : 'Daily accounts',
        }),
      ).toBeVisible()
      await expectVersion(page, locale)
    })
  }
})

test.describe('language and color mode', () => {
  test.describe('with a German browser', () => {
    test.use({ locale: 'de-DE' })

    for (const [state, target] of [
      ['signed in', '/de-DE?a=1#x'],
      ['signed out', '/de-DE/sign-in'],
    ] as const) {
      test(`leads from the root to German when ${state}, without a cookie`, async ({ page, context }) => {
        if (state === 'signed in') await signIn(context)
        await page.goto('/?a=1#x')
        await expect(page).toHaveURL(target)
        await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
        // The cookies of the mock API are the session. The app sets none of its own.
        const names = (await context.cookies()).map((cookie) => cookie.name)
        expect(names.filter((name) => !['cashflut_account', 'cashflut_csrf'].includes(name))).toEqual([])
      })
    }

    test('keeps the chosen language', async ({ page }) => {
      await page.goto('/de-DE/sign-in')
      await page.getByRole('button', { name: 'Sprache: Deutsch' }).click()
      await page.getByRole('menuitemradio', { name: 'English' }).click()
      await expect(page).toHaveURL('/en-US/sign-in')
      await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
      await page.goto('/')
      await expect(page).toHaveURL('/en-US/sign-in')
    })

    test.describe('and settings that are not valid', () => {
      // Nuxt logs the failed plugin of the settings as NUXT_E1005.
      test.use({ allowErrors: ['NUXT_E1005'] })

      test('shows the error page in German', async ({ page }) => {
        await page.route('**/config.json', (route) => route.fulfill({ json: { api_url: 'none' } }))
        await page.goto('/')
        await expect(page).toHaveURL('/de-DE')
        await expect(
          page.getByRole('heading', { level: 1, name: 'Cashflut kann nicht starten' }),
        ).toBeVisible()
        await expect(page.getByRole('button', { name: 'Erneut versuchen' })).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')
        await expect(page).toHaveTitle('Cashflut kann nicht starten - Cashflut')

        await page.getByRole('button', { name: 'Sprache: Deutsch' }).click()
        await page.getByRole('menuitemradio', { name: 'English' }).click()
        await expect(page.getByRole('heading', { level: 1, name: 'Cashflut cannot start' })).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', 'en-US')
        // The second switch needs the error page to be still there after the first one.
        await page.getByRole('button', { name: 'Language: English' }).click()
        await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
        await expect(
          page.getByRole('heading', { level: 1, name: 'Cashflut kann nicht starten' }),
        ).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')
      })
    })

    test.describe('and a page that does not exist', () => {
      // Nuxt logs the error that opens the error page as NUXT_E1005.
      test.use({ allowErrors: ['NUXT_E1005'] })

      test('switches the language of the error page', async ({ page, context }) => {
        await signIn(context)
        await page.goto('/de-DE/gibt-es-nicht')
        await expect(page.locator('html')).toHaveAttribute('lang', 'de-DE')
        await expect(page).toHaveTitle('Diese Seite gibt es nicht - Cashflut')
        // The switch works without a reload, so language and title follow it.
        await page.getByRole('button', { name: 'Sprache: Deutsch' }).click()
        await page.getByRole('menuitemradio', { name: 'English' }).click()
        await expect(page.getByRole('heading', { level: 1, name: 'This page does not exist' })).toBeVisible()
        await expect(page.locator('html')).toHaveAttribute('lang', 'en-US')
        await expect(page).toHaveTitle('This page does not exist - Cashflut')
      })
    })
  })

  test('keeps the full ring color on keyboard focus in both modes', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US/accounts')
    const add = page.getByRole('button', { name: 'Add account' })
    for (const mode of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
      await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
      await add.focus()
      await page.keyboard.press('Shift+Tab')
      await page.keyboard.press('Tab')
      await expect(add).toBeFocused()
      // The solid primary fill and the ring share a color. A translucent ring fails this comparison.
      await expect
        .poll(() =>
          add.evaluate((el) => {
            const style = getComputedStyle(el)
            return style.boxShadow.includes(style.backgroundColor)
          }),
        )
        .toBe(true)
    }
  })

  test('shows the chosen color mode on the sign-in page after signing out', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US')
    const color = page.locator('meta[name="theme-color"]')
    await expect(color).toHaveAttribute('content', '#296944')
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Your account' }).click()
    await page.getByRole('group', { name: 'Theme' }).getByRole('button', { name: 'Dark' }).click()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await expect(color).toHaveAttribute('content', '#88d1a2')
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await expect(page).toHaveURL('/en-US/sign-in')
    const button = page.getByRole('button', { name: 'Color mode' })
    await expect(button.locator('.theme-icon-dark')).toBeVisible()
    await expect(button.locator('.theme-icon-system')).toBeHidden()
    await page.reload()
    await expect(color).toHaveAttribute('content', '#88d1a2')
  })
})

test.describe('signed in', () => {
  test.beforeEach(({ context }) => signIn(context))

  for (const locale of ['en-US', 'de-DE']) {
    test('shows a delayed EUR quote in ' + locale, async ({ page, request }) => {
      await mock(request, 'euro-demo')
      await page.goto('/' + locale + '/transactions')
      const warning = page.getByText(
        locale === 'en-US' ? /One booking has no exchange rate/ : /Für einen Umsatz fehlt der Wechselkurs/,
      )
      const link = page.getByRole('link', { name: 'Demo Market', exact: true }).first()
      await link.waitFor()
      await expect(warning).toBeVisible()
      await mock(request, 'quote')
      await page.reload()
      await link.waitFor()
      await expect(warning).toHaveCount(0)
      await link.click()
      const panel = page.getByRole('dialog', { name: 'Demo Market' })
      await expect(panel).toContainText(/36[.,]00/)
      await expect(panel).toContainText(/45[.,]00/)
      await expectNoSidewaysScroll(page)
    })
  }

  test('shows bank names and omits missing subtitles', async ({ page, request }) => {
    await mock(request, 'portfolio-cash')
    for (const path of ['accounts', 'net-worth']) {
      await page.goto('/en-US/' + path)
      const row = (name: string) =>
        page.getByRole('main').getByRole('link', { name, exact: true }).first().locator('../..')
      await expect(row('Everyday account').locator('p').first()).toHaveText('Demo Bank')
      await expect(row('Scalable Verrechnungskonto').locator('p').first()).toHaveText('Scalable Capital')
      await expect(row('Holiday savings').locator('p')).toHaveCount(0)
    }
    await page.goto('/en-US/household')
    const shared = page.getByRole('link', { name: 'Joint account', exact: true }).first().locator('../..')
    await expect(shared).toBeVisible()
    await expect(shared).not.toContainText('Current account')
    await expect(shared.locator('p')).not.toHaveText(/^ ·/)
  })

  for (const [width, colorScheme] of [
    [390, 'light'],
    [390, 'dark'],
    [2560, 'dark'],
  ] as const) {
    test(`keeps booking actions separate at ${width}px in ${colorScheme} mode`, async ({ page }) => {
      await page.emulateMedia({ colorScheme })
      await page.setViewportSize({ width, height: 900 })
      await page.goto('/en-US/transactions')
      const first = page.getByRole('list', { name: 'Booked' }).getByRole('listitem').first()
      await expect(page.locator('a[href*="/transactions/pending/"][data-booking]').first()).toHaveCSS(
        'opacity',
        '0.65',
      )
      await expect(first.locator('[data-category-icon]')).toHaveCSS('width', '36px')
      await expect(first.locator('[data-category]')).toHaveCSS('border-top-style', 'dashed')
      await first.locator('[data-category]').click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('combobox', { name: 'Category' }).selectOption({ label: 'Living › Groceries' })
      await dialog.getByRole('button', { name: 'Save category' }).click()
      await expect(dialog).toContainText('Create a rule too?')
      await page.keyboard.press('Escape')
      await expect(first.locator('[data-category]')).toContainText('Groceries')
      await first.locator('[data-booking]').click()
      await expect(page).toHaveURL(/transactions\/0197/)
      await page.goto('/en-US/transactions')
      await page.getByRole('button', { name: 'Filters', exact: true }).click()
      await page.getByRole('button', { name: 'Select transactions' }).click()
      await first.getByRole('checkbox').check()
      await page.getByRole('button', { name: 'Add to project', exact: true }).click()
      await dialog.getByLabel('Project').selectOption({ label: 'Summer trip' })
    })
  }

  test('centers pages and keeps the booking columns separate', async ({ page }) => {
    for (const width of [2560, 1440, 390]) {
      await page.setViewportSize({ width, height: 900 })
      for (const path of ['en-US/settings', 'de-DE/settings', 'en-US/transactions']) {
        await page.goto('/' + path)
        const content = page.locator('[data-page-content]')
        await expect(content).toBeVisible()
        const frame = await page.locator('#main').boundingBox()
        const box = await content.boundingBox()
        expect(box!.width).toBe(
          Math.min(path.endsWith('settings') ? 880 : 1280, frame!.width - (width < 768 ? 32 : 64)),
        )
        expect(box!.x + box!.width / 2).toBeCloseTo(frame!.x + frame!.width / 2)
        if (!path.endsWith('transactions') || width < 1024) continue
        const search = page.getByRole('searchbox')
        await expect(search).toBeVisible()
        expect((await search.boundingBox())!.width).toBeLessThanOrEqual(520)
        const category = page.locator('[data-category]').first()
        await expect(category).toBeVisible()
        const account = category.locator('xpath=following-sibling::span[@title]')
        await expect(account).toBeVisible()
        const chip = await category.boundingBox()
        expect((await account.boundingBox())!.x).toBeGreaterThan(chip!.x + chip!.width)
      }
    }
  })

  test('keeps household counting after reload and a refused change', async ({ page, allowStatuses }) => {
    allowStatuses.push(403)
    await page.goto('/en-US/household')
    const share = page.getByRole('radio', { name: /Count my share/ })
    const payments = page.getByRole('radio', { name: /Count my contributions/ })
    await expect(share).toBeChecked()
    await share.press('ArrowLeft')
    await expect(payments).toBeChecked()
    await expect(page.getByText(/24,310.00/)).toBeVisible()
    await page.reload()
    await expect(payments).toBeChecked()
    await page.route('**/v1/household-counting', (route) =>
      route.fulfill({
        status: 403,
        contentType: 'application/problem+json',
        json: { code: 'forbidden', status: 403 },
      }),
    )
    await share.click()
    await expect(payments).toBeChecked()
    await expect(page.getByText(/24,310.00/)).toBeVisible()
  })
  test('opens the last paid contract before and after expiry without a household', async ({
    page,
    request,
  }) => {
    await mock(request, 'no-household')
    const link = '/en-US/contracts?payment=' + sampleId(400)
    for (const action of ['paid-up', 'expired']) {
      await mock(request, action)
      await page.goto(link)
      await expect(page.getByRole('dialog')).toContainText('Phone plan')
      await expect(page).toHaveURL(link)
      await page.keyboard.press('Escape')
      await expect(page.getByRole('button', { name: 'Phone plan', exact: true })).toBeVisible()
    }
  })
  test('keeps the payment link until the counting choice loads', async ({ page, request, allowStatuses }) => {
    await mock(request, 'counting-demo')
    await page.goto('/de-DE/contracts')
    await expect(page.getByRole('button', { name: 'Phone plan' })).toBeVisible()
    await expect(page.getByText('Rundfunkbeitrag')).toHaveCount(0)
    await expect(page.getByText('Home internet')).toHaveCount(0)
    await page.goto('/en-US/household')
    await page.getByRole('radio', { name: /Count my contributions/ }).click()
    await expect(page.getByText(/24,310.00/)).toBeVisible()
    allowStatuses.push(503)
    const hold = Promise.withResolvers<boolean>()
    await page.route(
      '**/v1/household-counting?reporting=EUR',
      async (route) => {
        await hold.promise
        await route.fulfill({
          status: 503,
          contentType: 'application/problem+json',
          json: { code: 'unavailable', status: 503 },
        })
      },
      { times: 1 },
    )
    await page.goto('/en-US/contracts?payment=' + sampleId(813))
    await expect(page.getByRole('dialog')).toHaveCount(0)
    hold.resolve(true)
    const retry = page.getByRole('button', { name: 'Try again' })
    await expect(retry).toBeVisible()
    await expect(page).toHaveURL(/payment=/)
    await retry.click()
    await expect(page.getByRole('dialog')).toContainText('800.00')
    await page.keyboard.press('Escape')
    await expect(page.getByText('Rundfunkbeitrag')).toHaveCount(0)
    await expect(page.getByText(/1,012\.99/).first()).toBeVisible()
    await page.goto('/en-US/household')
    await page.getByRole('radio', { name: /Count my share/ }).click()
    await expect(page.getByRole('radio', { name: /Count my share/ })).toBeChecked()
    await page.goto('/en-US/contracts?payment=' + sampleId(813))
    await expect(page.getByText(/42\.99/).first()).toBeVisible()
    await expect(page).not.toHaveURL(/payment=/)
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(page.getByText(/800\.00/)).toHaveCount(0)
    const phone = page.getByRole('button', { name: 'Phone plan', exact: true })
    await expect(phone).toHaveAccessibleDescription(/Give notice by/)
    await expect(phone).toHaveAttribute('data-badge', /Give notice by/)
    await page.goto('/de-DE/contracts?view=household')
    const group = page.getByRole('region', { name: 'Beiträge', exact: true })
    await expect(group.getByRole('button')).toHaveCount(2)
    await expect(group).toContainText('1.000,00')
    await group.getByRole('button', { name: 'Alex' }).click()
    await expect(page.getByRole('dialog')).toContainText('Rent')
    await expect(page.getByRole('dialog')).toContainText('Food')
  })
  test('shows a balanced settlement in the selected month', async ({ page, request }) => {
    await mock(request, 'counting-demo')
    await page.route('**/comparison?*', (route) =>
      route.fulfill({
        json: [alex.user_id, sampleId(2)].map((user_id, i) => ({
          user_id,
          currency: 'EUR',
          paid: i ? '300' : '500',
          cost: '400',
          difference: i ? '-100' : '100',
          shared_cost: '800',
          balance: '0',
        })),
      }),
    )
    await page.goto('/de-DE/household?month=2025-03')
    await expect(page.getByRole('heading', { name: /Wer hat im März/ })).toBeVisible()
    await expect(page.getByText(/Sam.*Alex/)).toBeVisible()
    await expect(page.getByText('100,00 €', { exact: true })).toBeVisible()
  })
  test('shows contribution schedules only in their scope', async ({ page, request }) => {
    await mock(request, 'report-demo')
    await page.goto('/de-DE/household')
    await page.getByRole('radio', { name: /Meine Beiträge/ }).click()
    await expect(page.getByText('812,99 €', { exact: true })).toBeVisible()
    await page.goto('/de-DE/contracts')
    const own = page.getByRole('region', { name: 'Dein Beitrag zum Haushalt' })
    await expect(own).toContainText('800,00')
    await own.getByRole('button').first().click()
    const panel = page.getByRole('dialog')
    await expect(panel).toBeVisible()
    await expect(panel.getByRole('button', { name: /Bearbeiten|Löschen/ })).toHaveCount(0)
    await page.keyboard.press('Escape')
    await page.getByRole('group', { name: 'Ansicht' }).getByRole('button', { name: 'Haushalt' }).click()
    await expect(page).toHaveURL(/view=household/)
    await expect(own).toHaveCount(0)
    await expect(page.getByRole('region', { name: 'Beiträge', exact: true })).toContainText('Alex')
  })
  test('switches the account page when switching language by keyboard', async ({ page }) => {
    await page.goto('/en-US/account')
    await page.getByRole('button', { name: /Language/ }).press('Enter')
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).press('Enter')
    await expect(page).toHaveURL('/de-DE/account')
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Dein Konto' })).toBeVisible()
  })

  test('leaves the deletion dialog behind when going back', async ({ page }) => {
    await page.goto('/en-US/account')
    await page.getByRole('button', { name: 'Review account deletion' }).click()
    await page.getByRole('button', { name: 'Delete account' }).click()
    await expect(page.getByRole('dialog')).toContainText('Parqet')
    await page.goBack()
    await expect(page.getByRole('dialog')).toHaveCount(0)
  })
  for (const [language, groups] of [
    ['en-US', ['Notifications', 'AI']],
    ['de-DE', ['Mitteilungen', 'KI']],
  ] as const) {
    test('settings groups in ' + language, async ({ page }) => {
      await page.goto('/' + language + '/settings?tab=unknown')
      const links = page.getByRole('main').getByRole('navigation').getByRole('link')
      await expect(links).toHaveText([...groups])
      await expect(links.first()).toHaveAttribute('aria-current', 'page')
      await expectAccessible(page)
      await links.nth(1).press('Enter')
      await expect(links.nth(1)).toHaveAttribute('aria-current', 'page')
      await page.reload()
      await expect(links.nth(1)).toHaveAttribute('aria-current', 'page')
      await expectAccessible(page)
      await links.first().click()
      await expectAccessible(page)
      await page.goBack()
      await expect(links.nth(1)).toHaveAttribute('aria-current', 'page')
      await page.goForward()
      await expect(links.first()).toHaveAttribute('aria-current', 'page')
      await page.goto('/' + language + '/settings#export')
      await expect(page).toHaveURL('/' + language + '/account?panel=export')
    })
  }

  for (const [locale, one, many, unreadable, unavailable] of [
    [
      'en-US',
      '1 unreadable entry',
      '3 unreadable entries',
      'Cashflut could not read the bank’s reply.',
      'The bank did not answer.',
    ],
    [
      'de-DE',
      '1 unlesbaren Umsatz',
      '3 unlesbare Umsätze',
      'Cashflut konnte die Antwort der Bank nicht lesen.',
      'Die Bank hat nicht geantwortet.',
    ],
  ] as const) {
    test(`shows and clears skipped entries in ${locale}`, async ({ page }) => {
      let count: number | undefined = 1
      await page.route('**/v1/accounts/*', async (route) => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...(await response.json()), unreadable_entries: count } })
      })
      await page.goto(`/${locale}/accounts/${joint}`)
      await expect(page.getByText(one)).toBeVisible()
      await expectAccessible(page)
      count = 3
      await page.reload()
      await expect(page.getByText(many)).toBeVisible()
      count = undefined
      await page.reload()
      await expect(page.getByRole('heading', { name: 'Joint account' })).toBeVisible()
      await expect(page.getByText(many)).toHaveCount(0)
    })

    test(`distinguishes bank replies in ${locale}`, async ({ page }) => {
      await page.route('**/v1/bank-connections*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        data.items[0].last_run = {
          ...data.items[0].last_run,
          state: 'failed',
          error_code: 'bank_response_unreadable',
        }
        data.items[1].last_run.error_code = 'bank_unavailable'
        await route.fulfill({ response, json: data })
      })
      await page.goto(`/${locale}/connections`)
      await page.getByRole('button', { name: 'Demo Bank' }).click()
      await expect(page.getByText(unreadable)).toBeVisible()
      await page.keyboard.press('Escape')
      await page.getByRole('button', { name: 'Sample Savings Bank' }).click()
      await expect(page.getByText(unavailable)).toBeVisible()
    })
  }

  for (const locale of ['en-US', 'de-DE']) {
    test('requires an established currency for manual actions in ' + locale, async ({ page, request }) => {
      await mock(request, 'empty-unit')
      await page.goto('/' + locale + '/accounts')
      await page.getByRole('link', { name: 'Joint account' }).click()
      await expect(
        page.getByText(locale === 'en-US' ? /EUR is for display only/ : /EUR dient hier nur zur Anzeige/),
      ).toBeVisible()
      const actions = page.getByRole('button', {
        name: /^(Add transaction|Umsatz eintragen|Set balance|Kontostand setzen)$/,
      })
      await expect(actions).toHaveCount(0)
      await mock(request, 'booking-unit')
      await page.reload()
      await expect(actions).toHaveCount(2)
    })

    test('shows both currencies on one account in ' + locale, async ({ page, request }) => {
      await mock(request, 'mixed')
      await page.setViewportSize({ width: 390, height: 844 })
      await page.goto('/' + locale + '/accounts')
      const row = page.getByRole('listitem').filter({ hasText: 'Joint account' })
      await expect(row).toContainText(/40[.,]00/)
      await expect(row).toContainText(/20[.,]00/)
      await expect(row).not.toContainText('XXX')
      await expectNoSidewaysScroll(page)
      await page.setViewportSize({ width: 1280, height: 800 })
      await row.getByRole('link').press('Enter')
      await expect(page.getByRole('heading', { name: 'Joint account' })).toBeVisible()
      await expect(
        page.getByText(locale === 'en-US' ? /accounts with one currency/ : /Konten mit einer Währung/),
      ).toBeVisible()
      await expect(
        page.getByRole('button', {
          name: /^(Add transaction|Umsatz eintragen|Set balance|Kontostand setzen)$/,
        }),
      ).toHaveCount(0)
      await expect(page.getByText(/40[.,]00/).first()).toBeVisible()
      await expectAccessible(page)
      await expectNoSidewaysScroll(page)
    })
  }
  for (const [locale, text] of Object.entries({
    'en-US': {
      expense: 'Expense',
      income: 'Income',
      pending: 'Card payment',
      prompt: 'Confirm the kind of Everyday account',
      kind: 'Kind',
      confirm: 'Confirm kind',
      missing: 'The bank gave no balance in EUR in the last sync.',
      waiting: 'The balance shows after the next sync.',
      failed: 'The last sync did not finish. The next one tries again.',
      set: 'Set balance',
      balance: 'Balance today',
      save: 'Save',
      amount: '1,200.50',
      source: 'Entered by hand',
    },
    'de-DE': {
      expense: 'Ausgabe',
      income: 'Einnahme',
      pending: 'Kartenzahlung',
      prompt: 'Kontoart von Everyday account bestätigen',
      kind: 'Art',
      confirm: 'Kontoart bestätigen',
      missing: 'Beim letzten Abruf hat die Bank keinen Kontostand in EUR gemeldet.',
      waiting: 'Der Kontostand erscheint nach dem nächsten Abruf.',
      failed: 'Der letzte Abruf wurde nicht abgeschlossen. Beim nächsten Abruf wird es erneut versucht.',
      set: 'Kontostand setzen',
      balance: 'Stand heute',
      save: 'Speichern',
      amount: '1.200,50',
      source: 'Von Hand eingetragen',
    },
  })) {
    test(`names bare transactions and takes a missing balance in ${locale}`, async ({ page, request }) => {
      await mock(request, 'sparse')
      await page.goto(`/${locale}/accounts`)
      await expect(page.getByRole('listitem').filter({ hasText: 'Everyday account' })).toContainText(
        text.missing,
      )
      await page.getByRole('link', { name: 'Everyday account' }).click()
      const main = page.getByRole('main')
      for (const title of [text.expense, text.income, text.pending]) {
        await expect(main.getByText(title, { exact: true }).first()).toBeVisible()
      }
      // A purpose that is the title stands there once.
      const row = main.getByRole('listitem').filter({ hasText: 'Refund for a ticket' })
      await expect(row.getByRole('link', { name: 'Refund for a ticket', exact: true })).toBeVisible()
      await expect(row.getByText('Refund for a ticket', { exact: true })).toHaveCount(1)
      await expectAccessible(page)
      await page.setViewportSize({ width: 390, height: 844 })
      await expectNoSidewaysScroll(page)

      await main.getByRole('button', { name: text.set }).focus()
      await page.keyboard.press('Enter')
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel(text.balance).fill(text.amount)
      await expectAccessible(page)
      await page.keyboard.press('Enter')
      await expect(dialog).toBeHidden()
      expect(await sent(request)).toMatchObject({ amount: '1200.50', currency: 'EUR' })
      await expect(main.getByText(text.source)).toBeVisible()
      await expect(main.getByText(text.missing)).toBeVisible()
    })

    test(`asks for an open kind until it is confirmed in ${locale}`, async ({ page, request }) => {
      await mock(request, 'sparse')
      await page.goto(`/${locale}/connections`)
      const prompt = page.getByRole('region', { name: text.prompt })
      await expect(prompt.getByLabel(text.kind)).toHaveValue('current')
      await expectAccessible(page)
      await prompt.getByRole('button', { name: text.confirm }).focus()
      await page.keyboard.press('Enter')
      await expect(prompt).toHaveCount(0)
      expect(await sent(request)).toEqual({ kind: 'current' })

      await mock(request, 'sparse')
      await page.goto(`/${locale}/accounts`)
      await page.getByRole('link', { name: 'Everyday account' }).click()
      await prompt.getByLabel(text.kind).selectOption('savings')
      await prompt.getByRole('button', { name: text.confirm }).click()
      await expect(prompt).toHaveCount(0)
      expect(await sent(request)).toEqual({ kind: 'savings' })
    })

    test(`tells a waiting from a failed balance in ${locale}`, async ({ page, request }) => {
      for (const state of ['waiting', 'failed'] as const) {
        await mock(request, `balance-${state}`)
        await page.goto(`/${locale}/accounts`)
        await page.getByRole('link', { name: 'Everyday account' }).click()
        await expect(page.getByText(text[state])).toBeVisible()
        await expect(page.getByRole('button', { name: text.set })).toHaveCount(0)
      }
    })
  }

  test('starts a rule from the title of a bare transaction', async ({ page, request }) => {
    await mock(request, 'sparse')
    await page.goto('/de-DE/transactions')
    await page
      .getByRole('button', { name: /Einnahme,/ })
      .first()
      .click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('combobox').selectOption({ index: 1 })
    await dialog.getByRole('button', { name: 'Kategorie speichern' }).click()
    await page.getByRole('button', { name: 'Regel anlegen' }).click()
    await expect(page.getByRole('dialog').getByLabel(/Name/).first()).toHaveValue('Einnahme')
  })

  test('explains the remainder on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 720 })
    await page.goto('/en-US')
    await expect(page.getByText('€197.60').first()).toBeInViewport()
    await expect(page.getByText(/That is €[\d.]+ a day, \d+ days? to go/)).toBeVisible()
    await page.getByRole('button', { name: /^Contracts still to come/ }).click()
    await expect(page.getByRole('dialog').getByRole('link', { name: /Rent/ })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
    await expectAccessible(page)
    await page.goto('/en-US/available')
    await expect(page.getByText('€850.00')).toBeVisible()
    await page.getByText('How is this calculated?').press('Enter')
    await expect(page.getByText(/Estimated income/)).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
    await expectAccessible(page)
  })

  for (const [locale, text] of [
    ['de-DE', 'Fällig 01.01.2027'],
    ['en-US', 'Due Jan 1, 2027'],
  ] as const)
    test('names the due date in the row and the panel in ' + locale, async ({ page, request }) => {
      await mock(request, 'recurring-order')
      await page.goto('/' + locale + '/contracts')
      const row = page.getByRole('button', { name: 'Dues', exact: true })
      await expect(page.locator('main').getByText(text, { exact: true }).first()).toBeVisible()
      await row.click()
      await expect(page.locator('[data-slot=sheet-content]')).toContainText(text)
    })

  test('returns to the filtered date order and the expanded ended row', async ({ page, request }) => {
    await mock(request, 'recurring-order')
    const list = '/en-US/contracts?sort=next&account_id=' + sampleId(101)
    await page.goto(list)
    const running = page.getByRole('region', { name: 'Running contracts' })
    const names = ['Annual', 'Dues', 'Rent']
    const checkOrder = async () => {
      await expect(running.getByRole('button')).toHaveText(names.map((name) => new RegExp(name)))
      await expect(page).toHaveURL(list)
    }
    await checkOrder()
    const panel = page.locator('[data-slot=sheet-content]')
    for (const name of names) {
      const row = running.getByRole('button', { name, exact: true })
      await row.press('Enter')
      await expect(panel).toContainText(name)
      await page.goBack()
      await expect(row).toBeFocused()
      await checkOrder()
    }
    await page.locator('summary').filter({ hasText: 'Ended contracts' }).click()
    const gym = page.getByRole('button', { name: 'Old gym', exact: true })
    for (const back of [false, true]) {
      await gym.press('Enter')
      await expect(panel).toContainText('Old gym')
      if (back) {
        await page.reload()
        await expect(panel).toContainText('Old gym')
        await page.goBack()
      } else await page.keyboard.press('Escape')
      await expect(gym).toBeFocused()
      await checkOrder()
    }
  })

  for (const mode of ['share', 'contributions']) {
    test('reviews estimates and exports each scope in ' + mode, async ({ page, request }) => {
      if (mode === 'contributions') await mock(request, mode)
      for (const fixture of ['personal-only', 'joint-only', 'mixed-income']) {
        await mock(request, 'short-history')
        if (fixture !== 'personal-only') await mock(request, fixture)
        await page.goto('/en-US/forecast')
        await expect(page.getByText('No forecast yet.')).toBeVisible()
        const links = page.getByRole('link', { name: /Review income suggestions/ })
        const personal = fixture !== 'joint-only'
        const shared = mode === 'share' && fixture !== 'personal-only'
        await expect(links).toHaveCount(Number(personal) + Number(shared))
        if (personal || shared) {
          await links.last().click()
          await expect(
            page.getByRole('button', { name: shared ? 'Confirm Joint rent' : 'Confirm New salary' }),
          ).toBeVisible()
        }
      }
      await page.goto('/en-US/contracts')
      await expect(page.getByRole('heading', { name: '3 suggestions' })).toBeVisible()
      await page.getByRole('button', { name: 'Dismiss New salary' }).click()
      await page.getByRole('button', { name: 'Dismiss Bike Insurance' }).click()
      await page.getByRole('alertdialog').getByRole('button', { name: 'Reject' }).click()
      await expect(page.getByText('Rejected suggestions (2)')).toBeVisible()
      await expect(page.getByText('Ended contracts (1)')).toBeVisible()
      for (const scope of ['Household', 'Personal']) {
        await page.getByRole('button', { name: scope, exact: true }).click()
        const active = page.getByRole('button', { name: scope, exact: true, pressed: true })
        await expect(active).toBeVisible()
        await page.mouse.move(0, 0)
        await expect
          .poll(() =>
            active.evaluate(
              (el) =>
                getComputedStyle(el).backgroundColor !==
                  getComputedStyle(el.parentElement!).backgroundColor &&
                getComputedStyle(el).backgroundColor !== 'rgba(0, 0, 0, 0)',
            ),
          )
          .toBe(true)
        const home = scope === 'Household'
        const name = home ? 'Home internet' : 'Phone plan'
        await expect(page.getByRole('button', { name, exact: true })).toBeVisible()
        await expect(page.getByText(/Rejected suggestions/)).toHaveCount(home ? 0 : 1)
        await page.getByRole('button', { name: 'Expenses', exact: true }).click()
        await expect(page).toHaveURL(/direction=cost/)
        const download = page.waitForEvent('download')
        await page.getByRole('button', { name: 'Download CSV' }).click()
        expect(await readFile(await (await download).path(), 'utf8')).toBe('direction,name\ncost,' + name)
        await page.getByRole('button', { name: 'All', exact: true }).click()
      }
    })
  }

  test('keeps a distance between the rejected suggestions', async ({ page, request }) => {
    await mock(request, 'contracts-picture')
    await page.goto('/en-US/contracts')
    await page.locator('summary').filter({ hasText: 'Rejected suggestions' }).click()
    const income = (await page.getByRole('button', { name: 'Restore suggestion' }).boundingBox())!
    const costs = page.getByRole('region', { name: 'Rejected suggestions' }).getByRole('list')
    expect((await costs.boundingBox())!.y - (income.y + income.height)).toBeGreaterThanOrEqual(8)
  })

  test('uses the same row and panel for both directions', async ({ page, request }) => {
    await mock(request, 'short-history')
    await page.goto('/en-US/contracts?sort=next')
    const figures = page.getByRole('region', { name: 'Monthly averages' })
    await expect(figures).toContainText('€0.00')
    await page.getByRole('button', { name: 'Dismiss New salary' }).click()
    await page.locator('summary').filter({ hasText: 'Rejected suggestions' }).click()
    await page.getByRole('button', { name: 'Restore suggestion' }).click()
    await page.getByRole('button', { name: 'Confirm New salary' }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click()
    await expect(figures).toContainText('€1,000.00')
    await expect(figures).toContainText('€967.01')
    await expect(page.getByText('New salary', { exact: true })).toHaveCount(1)
    const cost = page.getByRole('button', { name: 'Phone plan', exact: true })
    const income = page.getByRole('button', { name: 'New salary', exact: true })
    const shape = (node: Element) => node.parentElement?.parentElement?.outerHTML.split('>')[0]
    expect(await cost.evaluate(shape)).toEqual(await income.evaluate(shape))
    await cost.click()
    const panel = page.locator('[data-slot=sheet-content]')
    await expect(panel).toContainText('Phone plan')
    await expectAccessible(page)
    await page.keyboard.press('Escape')
    await expect(cost).toBeFocused()
    await income.press('Enter')
    await expect(panel).toContainText('New salary')
    await expect(panel.getByRole('link')).toHaveAttribute('href', /payments\//)
    await expect(panel.getByRole('button', { name: /Documents/ })).toHaveCount(0)
    await expect(page).toHaveURL(/payment=/)
    await page.reload()
    await expect(panel).toContainText('New salary')
    await page.goBack()
    await expect(page).toHaveURL(/contracts\?sort=next$/)
    await expect(panel).toHaveCount(0)
    await page.getByRole('button', { name: 'Income', exact: true }).click()
    await expect(cost).toHaveCount(0)
    await expect(income).toHaveCount(1)
  })

  test('keeps the recurring order, downloads income and uses the next salary', async ({ page }) => {
    await page.goto('/en-US/contracts?view=household')
    await page.getByRole('button', { name: 'Add', exact: true }).press('Enter')
    await page.getByRole('menuitem', { name: 'Add income' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name', { exact: true }).fill('Salary')
    await dialog.getByLabel('Account', { exact: true }).selectOption({ label: 'Joint account' })
    await dialog.getByLabel('Amount of one payment').fill('300')
    await dialog.getByLabel('Next due date').fill('2027-01-15')
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await page.getByLabel('Sort by', { exact: true }).selectOption('name')
    await expect(page).toHaveURL(/sort=name/)
    await page.reload()
    await expect(page.getByLabel('Sort by', { exact: true })).toHaveValue('name')
    await page.getByRole('button', { name: 'Salary', exact: true }).click()
    await page.getByRole('button', { name: 'Edit income' }).click()
    await dialog.getByLabel('Effective date').fill('2027-03-01')
    await dialog.getByLabel('New amount').fill('350')
    await dialog.getByLabel('Amount of one payment').fill('320')
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await page.reload()
    await page.getByRole('button', { name: 'Salary', exact: true }).press('Enter')
    await expect(page.getByText('Mar 1, 2027 · €350.00', { exact: true })).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(
      page
        .getByRole('region', { name: 'Income', exact: true })
        .getByText('€320.00 per month', { exact: true })
        .first(),
    ).toBeVisible()
    const download = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Download CSV' }).click()
    expect((await download).suggestedFilename()).toBe('recurring.csv')
    await page.goto('/en-US')
    await page.getByRole('button', { name: 'Period', exact: true }).click()
    await dialog.getByRole('radio', { name: /From salary to salary/ }).check()
    await expect(dialog.getByLabel('Your salary')).toContainText('Salary · last €320.00')
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toHaveCount(0)
    await expect(page.getByText('Left until your next salary')).toBeVisible()
    await page.goto('/en-US/available')
    await expect(page.getByText('Through Jun 24, 2026')).toBeVisible()
  })

  test('opens the selected account and payment in both views', async ({ page, request }) => {
    await mock(request, 'shared-income')
    for (const view of ['person', 'household']) {
      await page.goto('/en-US?view=' + view + '&account_id=' + joint)
      const payment = page.getByRole('link', { name: /Home internet/ })
      const total = view === 'person' ? '€20.00' : '€40.00'
      await expect(payment).toContainText(total)
      await expect(page.getByRole('link', { name: /Shared income/ })).toContainText(
        view === 'person' ? '€50.00' : '€100.00',
      )
      await expect(page.getByRole('link', { name: /Settled income/ })).toHaveCount(0)
      await expect(page.getByRole('link', { name: /Phone plan/ })).toHaveCount(0)
      await payment.click()
      await expect(page).toHaveURL(/view=household/)
      await expect(page.getByRole('dialog')).toContainText('Home internet')
    }
  })

  test.describe('overview retries', () => {
    test.use({ allowStatuses: [401, 503] })
    for (const endpoint of ['spaces/*/sorting', 'budgets', 'bank-connections', 'net-worth', 'overview']) {
      test('retries ' + endpoint, async ({ page }) => {
        let fail = true
        await page.route('**/v1/spaces/*/sorting*', async (route) => {
          const response = await route.fetch()
          await route.fulfill({ response, json: { ...(await response.json()), unsorted: 2, suggested: 1 } })
        })
        await page.route('**/v1/' + endpoint + '*', (route) =>
          fail ? route.fulfill({ status: 503, json: { code: 'unavailable' } }) : route.fallback(),
        )
        await page.goto('/en-US')
        const retry = page
          .getByRole('main')
          .getByRole('button', { name: /Try again/ })
          .first()
        await expect(retry).toBeVisible()
        const renewal = page.getByRole('button', { name: 'Renew consent Sample Savings Bank' })
        if (endpoint === 'overview') await expect(renewal).toHaveCount(1)
        fail = false
        await retry.click()
        await expect(retry).toBeHidden()
        await expect(renewal).toHaveCount(1)
        await expect(page.getByRole('main').locator('a[href$="/sorting"]')).toContainText(
          '6 transactions without a category',
        )
        await expect(page.getByRole('main').getByText('€12,299.37').first()).toBeVisible()
      })
    }
  })

  test('keeps a parent mark on a child booking after reload', async ({ page }) => {
    await page.goto('/en-US/categories?space=' + householdSpace.id)
    await page
      .getByRole('button', { name: /^Living/ })
      .first()
      .click()
    await page.getByRole('button', { name: 'Violet', exact: true }).click()
    await page.getByRole('button', { name: 'Sun', exact: true }).click()
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
    await page.goto('/en-US/transactions')
    await page.reload()
    const row = page.getByRole('listitem').filter({ hasText: 'Green Grocer' }).first()
    const mark = row.locator('[data-category-icon]')
    await expect(mark).toHaveAttribute('data-category-icon', 'sun')
    await expect
      .poll(() => mark.evaluate((element) => (element instanceof HTMLElement ? element.style.color : '')))
      .toBe('var(--category-violet)')
  })

  test('opens an earlier month and returns to the running one', async ({ page }) => {
    await page.goto('/en-US')
    await expect(page.getByText('€197.60').first()).toBeVisible()
    await expect(page.getByRole('main').locator('a[href$="/sorting"]')).toHaveCount(0)
    await page.goto('/en-US?month=2025-12')
    await expect(page.getByText('€197.60')).toHaveCount(0)
    await expect(page.getByText('Left: December 2025')).toBeVisible()
    await page.getByRole('button', { name: 'Previous month' }).click()
    await expect(page).toHaveURL(/month=2025-11/)
    await expect(page.getByText('Left: November 2025')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Renew consent Sample Savings Bank' })).toHaveCount(1)
  })

  test('identifies an excluded account alongside a usable total', async ({ page }) => {
    await page.route('**/v1/overview*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.currencies[0].lines.push({
        account_id: joint,
        kind: 'unknown_source',
        name: 'Joint account',
        currency: 'EUR',
      })
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/available')
    await expect(page.getByText('€850.00')).toBeVisible()
    await expect(page.getByText(/source is unknown/)).toBeVisible()
    await page.getByRole('main').getByRole('link', { name: 'Joint account', exact: true }).click()
    await expect(page).toHaveURL('/en-US/accounts/' + joint)
  })

  test('offers a fresh balance and refreshes the available money after a booking', async ({
    page,
    request,
  }) => {
    let restored = false
    await page.route('**/v1/overview*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      if (!restored) {
        data.currencies[0] = {
          currency: 'EUR',
          lines: [{ account_id: savings, kind: 'unknown_source', name: 'Holiday savings', currency: 'EUR' }],
        }
      }
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/available')
    await expect(page.getByText('No total for EUR')).toBeVisible()
    await page.getByRole('button', { name: 'Set balance' }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toBeHidden()
    restored = true
    await mock(request, 'new-transaction')
    await expect(page.getByText('€850.00')).toBeVisible()
  })

  test('rejects a cycle without showing a partial total', async ({ page }) => {
    await page.route(/\/v1\/accounts(\?.*)?$/, async (route) => {
      const response = await route.fetch()
      await route.fulfill({ response, json: { ...(await response.json()), next_cursor: 'again' } })
    })
    await page.goto('/en-US/accounts')
    await expect(page.getByRole('alert')).toBeVisible({ timeout: 15000 })
    await expect(page.getByRole('link', { name: 'Joint account' })).toHaveCount(0)
    await expect(page.locator('#layout-menu')).toHaveCount(0)
  })
  for (const household of [false, true]) {
    test('wide account groups fill the row with household=' + household, async ({ page, request }) => {
      if (!household) await mock(request, 'no-household')
      await page.goto('/en-US/accounts')
      const daily = page.getByRole('region', { name: 'Daily accounts' })
      await expect(daily).toBeVisible()
      for (const width of [1280, 1440, 1920, 2560]) {
        await page.setViewportSize({ width, height: 1080 })
        const first = (await daily.boundingBox())!
        const last = (await page.getByRole('region', { name: 'Savings' }).boundingBox())!
        expect(last.y).toBe(first.y)
        // The page is at most this wide, and a narrower window leaves it less.
        if (width >= 1920) expect(last.x + last.width - first.x).toBe(1280)
        await expectNoSidewaysScroll(page)
      }
    })
  }

  test('keeps a balance below a long name at the right edge', async ({ page }) => {
    await page.goto('/de-DE/accounts')
    const row = page.getByRole('listitem').filter({ hasText: 'Shared card' })
    for (const width of [360, 1280, 1440]) {
      await page.setViewportSize({ width, height: 900 })
      const box = (await row.boundingBox())!
      const balance = (await row.getByText('-120,40').boundingBox())!
      // The padding of the row is left.
      expect(box.x + box.width - (balance.x + balance.width)).toBeCloseTo(16, 0)
    }
  })

  test('shows the accounts in two groups with the own part', async ({ page }) => {
    await page.goto('/en-US/accounts')
    await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Daily accounts', 'Savings'])
    const row = page.getByRole('listitem').filter({ hasText: 'Joint account' })
    await expect(row).toContainText('€3,456.78')
    await expect(row).toContainText('Your share 50%')
    await expect(row).toContainText('your part €1,728.39')
    await expect(row).toContainText('Unassigned 20%')
    await expectAccessible(page)
  })

  test('formats the amounts in German', async ({ page }) => {
    await page.goto('/de-DE/accounts')
    await expect(page.getByRole('listitem').filter({ hasText: 'Joint account' })).toContainText('3.456,78 €')
    await expectAccessible(page)
  })

  test('offers the accounts when none is selected', async ({ page }) => {
    await page.route('**/v1/overview*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.currencies = []
      data.settings.choices = data.defaults.map(({ account_id }: { account_id: string }) => ({
        account_id,
        included: false,
      }))
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/available')
    await expect(page.getByText(/No accounts selected/)).toBeVisible()
    await expect(page.getByText('No accounts to show')).toHaveCount(0)
    await page.getByRole('button', { name: 'Choose accounts' }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
  })

  test('counts from salary to salary and lists what is still to come', async ({ page, request }) => {
    await mock(request, 'salary')
    await page.goto('/en-US')
    await expect(page.getByText('Left until the end of the month')).toBeVisible()
    await page.getByRole('button', { name: 'Period', exact: true }).click()
    const panel = page.getByRole('dialog')
    await expectAccessible(page)
    await panel.getByRole('radio', { name: /From salary to salary/ }).check()
    await panel.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(panel).toBeHidden()
    expect(await sent(request)).toMatchObject({ horizon: 'salary', include_open: true })
    await expect(page.getByText('Left until your next salary')).toBeVisible()

    await page.getByRole('button', { name: /^Income still to come/ }).click()
    await expect(panel.getByRole('listitem')).toHaveCount(1)
    await expect(panel.getByRole('link', { name: /Refund/ })).toContainText('€65.00')
    await expectAccessible(page)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Contracts still to come/ }).click()
    await expect(panel.getByRole('listitem')).toHaveCount(2)
    await expect(panel.getByRole('link', { name: /Rent/ })).toContainText('€450.00')
    await expectAccessible(page)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Saved/ }).click()
    await expect(panel.getByRole('link', { name: /Already booked/ })).toContainText('€300.00')
    await page.keyboard.press('Escape')
    await page.getByRole('link', { name: /^Already spent/ }).click()
    await expect(page).toHaveURL(/statistics\/transactions\?.*figure=spending.*period=own/)

    // Statistics and budgets follow the same choice. An earlier period is named by its days.
    await page.goto('/en-US/statistics')
    await expect(page.getByText('This period is not over yet.')).toBeVisible()
    await page.getByRole('button', { name: 'Previous period' }).click()
    await expect(
      page
        .getByRole('main')
        .getByText(/ 28.* to .* 27/)
        .first(),
    ).toBeVisible()
    await page.goto('/en-US/budgets')
    await expect(
      page
        .getByRole('main')
        .getByText(/ 28.* to .* 27/)
        .first(),
    ).toBeVisible()
    await expectAccessible(page)
  })

  test('filters by account and leads to the available money from the panel', async ({ page }) => {
    await page.goto('/en-US')
    await expect(page.getByText('€197.60').first()).toBeVisible()
    const period = page.getByRole('button', { name: 'Period', exact: true })
    const panel = page.getByRole('dialog')
    const account = panel.getByLabel('Account', { exact: true })
    await period.click()
    await account.selectOption({ label: 'Joint account' })
    // The filter applies at once, without saving, and the address keeps it.
    await expect(page).toHaveURL(new RegExp('account_id=' + joint))
    await page.reload()
    await expect(page.getByText('Joint account only')).toBeVisible()
    await expect(page.getByText('€197.60')).toHaveCount(0)
    await period.click()
    await expect(account).toHaveValue(joint)
    await account.selectOption({ label: 'All accounts' })
    await expect(page).not.toHaveURL(/account_id=/)
    await page.reload()
    await expect(page.getByText('€197.60').first()).toBeVisible()
    await expect(page.getByText('Joint account only')).toHaveCount(0)

    await period.click()
    await panel.getByRole('link', { name: 'Available money' }).click()
    await expect(page).toHaveURL('/en-US/available')
    await expect(page.getByRole('heading', { level: 1, name: 'Available money' })).toBeVisible()
    await expect(page.getByText('€850.00')).toBeVisible()
  })

  test('keeps the name of a period that is one month ahead of the clock', async ({ page }) => {
    const now = new Date()
    const ahead = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1)).toISOString().slice(0, 7)
    const query = `month=${ahead}&figure=spending&from=${ahead}&to=${ahead}&reporting=EUR&period=own`
    await page.goto('/en-US/statistics/transactions?currency=EUR&' + query)
    await expect(page.getByRole('link', { name: 'Back to statistics' })).toHaveAttribute(
      'href',
      new RegExp('month=' + ahead),
    )
  })

  test('leaves out what is to come when the person turns it off', async ({ page }) => {
    await page.goto('/en-US')
    await expect(page.getByText('€197.60').first()).toBeVisible()
    await page.getByRole('button', { name: 'Period', exact: true }).click()
    const panel = page.getByRole('dialog')
    await panel.getByRole('switch').click()
    await panel.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByText('€716.60').first()).toBeVisible()
    await expect(page.getByText('Contracts still to come')).toHaveCount(0)
  })

  for (const [state, text] of [
    ['late', 'Your next salary is due but not booked yet.'],
    ['fallback', 'No current salary is known, so the calendar month counts.'],
    ['rate', 'An exchange rate is missing, so there is no total.'],
  ] as const) {
    test('says why the overview has no amount a day: ' + state, async ({ page }) => {
      await page.route('**/v1/overview?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        delete data.monthly[0].per_day
        if (state === 'late') Object.assign(data.period, { kind: 'salary', late: true })
        if (state === 'fallback') data.period.fallback = true
        if (state === 'rate') delete data.monthly[0].left
        await route.fulfill({ response, json: data })
      })
      await page.goto('/en-US')
      await expect(page.getByText(text)).toBeVisible()
      await expect(page.getByText(/a day, /)).toHaveCount(0)
    })
  }

  test('leads from an empty start page to the bank access', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US')
    await expect(page.getByText('No accounts to show')).toBeVisible()
    await page.getByRole('link', { name: 'Connect a bank' }).click()
    await expect(page).toHaveURL('/en-US/connections')
    await expect(page.getByRole('heading', { level: 1, name: 'Connections' })).toBeFocused()
  })

  test.describe('when the accounts do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers a retry', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/accounts')
      await expect(page.getByRole('alert')).toContainText('Something went wrong on the server')
      await mock(request, 'recover')
      await page.getByRole('button', { name: 'Try again' }).click()
      await expect(page.getByRole('link', { name: 'Joint account' })).toBeVisible()
    })
  })

  test('changes the shares and refuses more than 100 percent', async ({ page, request }) => {
    await page.goto('/en-US/accounts')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await page.getByRole('button', { name: 'Change shares' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Share of Alex in percent').fill('80')
    await expect(dialog.getByRole('status')).toContainText('at most')
    await expectAccessible(page)
    await dialog.getByLabel('Share of Alex in percent').fill('33.34')
    const save = dialog.getByRole('button', { name: 'Save shares' })
    await expect(save).toBeDisabled()
    await dialog.getByLabel('Share of Sam in percent').fill('66.66')
    await save.click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({
      accounts: [
        { account_id: joint, shares: [{ user_id: alex.user_id, percent: '33.34' }, { percent: '66.66' }] },
      ],
    })
    await page.reload()
    await page.getByRole('button', { name: 'Change shares' }).click()
    await expect(dialog.getByLabel('Share of Alex in percent')).toHaveValue('33.34')
  })

  test('keeps the draft until the member reviews a newer split', async ({ page, request, allowStatuses }) => {
    allowStatuses.push(409)
    await page.goto('/en-US/accounts')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await page.getByRole('button', { name: 'Change shares' }).click()
    const panel = page.getByRole('dialog')
    const alexInput = panel.getByLabel('Share of Alex in percent')
    await alexInput.fill('60')
    await panel.getByLabel('Share of Sam in percent').fill('40')
    await page.route(
      '**/v1/households/*/shares',
      async (route) => {
        const body = route.request().postDataJSON()
        expect(body.accounts[0].original.shares.map((s: { percent: string }) => s.percent)).toEqual([
          '50',
          '30',
        ])
        body.accounts[0].shares[0].percent = '70'
        body.accounts[0].shares[1].percent = '30'
        expect((await route.fetch({ postData: body })).status()).toBe(204)
        await route.fulfill({
          status: 409,
          contentType: 'application/problem+json',
          json: { title: 'Conflict', code: 'shares_changed', status: 409 },
        })
      },
      { times: 1 },
    )
    const save = panel.getByRole('button', { name: 'Save shares' })
    await save.click()
    await expect(panel.getByRole('alert')).toContainText('The shares changed')
    await expect(panel.getByText(/Alex · 70/)).toBeVisible()
    await expect(alexInput).toHaveValue('60')
    await expect(save).toBeDisabled()
    await panel.getByRole('button', { name: 'I reviewed the shares' }).click()
    await save.click()
    await expect(panel).toBeHidden()
    expect((await sent(request)).accounts[0]).toMatchObject({
      original: { shares: [{ percent: '70' }, { percent: '30' }] },
      shares: [{ percent: '60' }, { percent: '40' }],
    })
  })

  test('shows only contact details for members and saves one split for all accounts', async ({
    page,
    request,
  }) => {
    await page.goto('/en-US/household')
    await page.getByRole('button', { name: /Sam.*sam@example/ }).press('Enter')
    const panel = page.getByRole('dialog')
    await expect(panel).toContainText('sam@example.com')
    await expect(panel.locator('input')).toHaveCount(0)
    await expect(panel).not.toContainText('IBAN')
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Change shares' }).click()
    await panel.getByRole('button', { name: 'Same for all accounts' }).click()
    await panel.getByRole('button', { name: 'Split equally' }).click()
    await panel.getByRole('button', { name: 'Save shares' }).click()
    await expect(panel).toBeHidden()
    expect((await sent(request)).accounts).toHaveLength(2)
    await page.reload()
    await expect(page.getByText('Shared costs, split 50 to 50')).toBeVisible()
    await page.getByRole('button', { name: 'Change shares' }).click()
    await expect(panel.getByRole('button', { name: 'Same for all accounts' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(panel.getByRole('button', { name: 'Save shares' })).toBeDisabled()
  })

  test('names a member without a name by the address', async ({ page }) => {
    await page.route('**/v1/accounts/*', async (route) => {
      const response = await route.fetch()
      const account = (await response.json()) as { shares: { name: string }[] }
      for (const share of account.shares) share.name = ''
      await route.fulfill({ response, json: account })
    })
    await page.goto('/en-US/accounts')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await expect(page.getByRole('term').filter({ hasText: 'sam@example.com' })).toBeVisible()
  })

  test('restores just the kind and hides editing from another member', async ({ page, request }) => {
    await page.goto('/en-US/accounts')
    await page.getByRole('link', { name: 'Everyday account' }).click()
    await page.getByRole('button', { name: 'Edit account' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.locator('option[value="cash"]')).toBeDisabled()
    await dialog.getByRole('button', { name: 'Use the bank’s kind' }).click()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('definition').filter({ hasText: /^Savings account$/ })).toBeVisible()
    expect(await sent(request)).toEqual({ reset_kind: true })
    await expect(page.getByRole('heading', { level: 1, name: 'Everyday account' })).toBeVisible()
    await page.goto('/en-US/accounts/01970000-0000-7000-8000-000000000104')
    await expect(page.getByRole('heading', { level: 1, name: 'Shared card' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Edit account' })).toHaveCount(0)
  })

  test('offers the German fixed-term label', async ({ page }) => {
    await page.goto(`/de-DE/accounts/${savings}`)
    await page.getByRole('button', { name: 'Konto bearbeiten' }).click()
    await expect(page.getByRole('dialog').locator('option[value="fixed_term"]')).toHaveText('Festgeld')
  })

  test('renames and deletes an account that no connection reads', async ({ page }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Edit account' }).click()
    await expect(page.getByRole('button', { name: /Use the bank/ })).toHaveCount(0)
    await page.getByRole('dialog').getByLabel('Name').fill('Travel fund')
    await page.getByRole('dialog').getByLabel('Kind').selectOption('fixed_term')
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Travel fund' })).toBeVisible()
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(page.getByRole('definition').filter({ hasText: /^Fixed-term deposit$/ })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Delete account' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete account' }).click()
    await expect(page).toHaveURL('/en-US/accounts')
    await expect(page.getByRole('link', { name: 'Travel fund' })).toHaveCount(0)
  })

  test('adds an account to the household and takes it back', async ({ page, request }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Add to Home' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('button', { name: 'Take back' })).toBeVisible()
    await page.getByRole('button', { name: 'Take back' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Take back' }).click()
    await expect(page.getByRole('button', { name: 'Add to Home' })).toBeVisible()
    expect((await sent(request)).household_id).toBeNull()
  })

  test.describe('an account that is not there', () => {
    test.use({ allowStatuses: [401, 404] })
    test('says so', async ({ page }) => {
      await page.goto('/en-US/accounts/01970000-0000-7000-8000-000000000999')
      await expect(page.getByText('This account is not there')).toBeVisible()
    })
  })

  test('keeps a converted income removable without linking to unavailable history', async ({ page }) => {
    const path = '/v1/transactions/' + sampleId(1003)
    const target = sampleId(400)
    const detail = '**' + path + '?reporting=EUR'
    await page.route(detail, async (route) => {
      const response = await route.fetch()
      await route.fulfill({
        response,
        json: {
          ...(await response.json()),
          recurring_link: {
            income: true,
            target_id: target,
            name: 'Monthly contribution',
            active: false,
            explicit: true,
            reason: 'ineligible',
            history_unavailable: true,
          },
        },
      })
    })
    const loaded = page.waitForResponse(detail)
    await page.goto('/en-US' + path.slice(3))
    expect((await loaded).ok()).toBe(true)
    await expect(page.getByText('Monthly contribution', { exact: true })).toBeVisible()
    await expect(page.locator('a[href$="/payments/' + target + '"]')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Remove assignment' })).toBeEnabled()
    await expect(page.getByRole('button', { name: 'Change assignment' })).toBeEnabled()
  })

  for (const income of [false, true]) {
    for (const kind of ['automatic', 'inactive', 'explicit']) {
      test(
        'reserves the scheduled date for ' + kind + ' ' + (income ? 'income' : 'spending'),
        async ({ page }) => {
          const path = '/v1/transactions/' + sampleId(income ? 1003 : 1000)
          const id = sampleId(400)
          let saved = ''
          const detail = '**' + path + '?reporting=EUR'
          await page.route(detail, async (route) => {
            const response = await route.fetch()
            await route.fulfill({
              response,
              json: {
                ...(await response.json()),
                recurring_link: {
                  income,
                  target_id: id,
                  name: 'Monthly',
                  active: !!saved || kind !== 'inactive',
                  explicit: !!saved || kind !== 'automatic',
                  reason: !saved && kind === 'inactive' ? 'ineligible' : undefined,
                  due_on: saved || (kind === 'automatic' ? '2026-02-03' : '2026-05-01'),
                },
              },
            })
          })
          await page.route('**' + path + '/recurrence', (route) => {
            if (route.request().method() === 'PUT') {
              saved = route.request().postDataJSON().due_on
              return route.fulfill({ status: 204 })
            }
            return route.fulfill({
              json: {
                income,
                interval: 'monthly',
                items: [
                  {
                    id,
                    name: 'Monthly',
                    account_id: savings,
                    currency: 'EUR',
                    amount: '10',
                    interval: 'monthly',
                    matches: true,
                    due_on: kind === 'automatic' ? '2026-02-01' : '2026-04-25',
                  },
                ],
              },
            })
          })
          await page.goto('/en-US' + path.slice(3))
          await page.getByRole('button', { name: 'Change assignment' }).click()
          const refreshed = page.waitForResponse(detail)
          await page.getByRole('button', { name: 'Save assignment' }).click()
          const expected =
            kind === 'explicit' ? '2026-05-01' : kind === 'inactive' ? '2026-04-25' : '2026-02-01'
          expect((await refreshed).ok()).toBe(true)
          expect(saved).toBe(expected)
          await expect(page.getByRole('button', { name: 'Save assignment' })).toBeHidden()
          await page.getByRole('button', { name: 'Change assignment' }).click()
          await expect(page.getByLabel('Due date this payment covers')).toHaveValue(expected)
        },
      )
    }
  }

  test('assigns a cost, opens its payments and removes it', async ({ page }) => {
    await page.goto('/en-US/transactions/' + sampleId(1000))
    await page.getByRole('button', { name: 'Assign payment' }).click()
    await page.getByLabel('Contract', { exact: true }).selectOption(sampleId(400))
    await page.getByLabel('Which payments belong here?').selectOption('future')
    await page.getByRole('button', { name: 'Save assignment' }).click()
    await page.getByRole('link', { name: 'Phone plan' }).click()
    await page.getByRole('link', { name: /Corner Bakery/ }).click()
    await page.getByRole('button', { name: 'Remove assignment' }).click()
    await expect(page.getByText(/Assignment removed/)).toBeVisible()
  })

  test('creates an income from a receipt on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto('/en-US/transactions/' + sampleId(1003))
    await page.getByRole('button', { name: 'Assign payment' }).click()
    await page.getByRole('button', { name: 'Create recurring income' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('Name', { exact: true })).toHaveValue('Example Employer')
    await expect(dialog.getByLabel('Amount of one payment')).toHaveValue('2850.00')
    await dialog.getByLabel('Name', { exact: true }).fill('Monthly salary')
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await page.getByRole('link', { name: 'Monthly salary' }).click()
    await page.getByRole('button', { name: 'Add payment' }).click()
    await expect(page.getByLabel('Booked payment', { exact: true })).toBeVisible()
    await expectNoSidewaysScroll(page)
  })

  test('groups a recipient privately and reloads by booking ID', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto('/en-US/transactions/' + sampleId(1000))
    await page.getByRole('link', { name: 'View recipient' }).press('Enter')
    await expect(page.getByRole('heading', { name: 'Corner Bakery' })).toBeVisible()
    await page.getByRole('button', { name: 'Manage groups' }).click()
    await page.getByLabel('Group name', { exact: true }).fill('Daily errands')
    await page.getByRole('button', { name: 'Include name' }).click()
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Daily errands' })).toBeVisible()
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Daily errands' })).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    const persisted = await page.evaluate(async () => {
      const keys = await caches.keys()
      const requests = await Promise.all(
        keys.map(async (key) => (await (await caches.open(key)).keys()).map((r) => r.url)),
      )
      return JSON.stringify([localStorage, sessionStorage, location.href, requests])
    })
    expect(persisted).not.toMatch(/Corner Bakery|Daily errands|v1\/(transactions|recipients)/)
  })

  for (const [locale, searchLabel, filtersLabel, selectionLabel, bookedLabel] of [
    ['en-US', 'Search name or purpose', 'Filters', 'Select transactions', 'Booked'],
    ['de-DE', 'Name oder Verwendungszweck', 'Filter', 'Umsätze auswählen', 'Gebucht'],
  ]) {
    test(`keeps booking filters and selection usable at 360px in ${locale}`, async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 800 })
      await page.goto(`/${locale}/transactions`)
      const filters = page.getByRole('button', { name: filtersLabel, exact: true })
      const search = page.getByRole('searchbox', { name: searchLabel })
      const searchBounds = (await search.boundingBox())!
      const filterBounds = (await filters.boundingBox())!
      expect(searchBounds.width).toBeGreaterThan(300)
      expect(searchBounds.y + searchBounds.height).toBeLessThan(filterBounds.y)

      const row = page
        .getByRole('list', { name: bookedLabel })
        .getByRole('listitem')
        .filter({ has: page.getByRole('link', { name: 'Corner Bakery', exact: true }) })
        .first()
      const link = row.getByRole('link', { name: 'Corner Bakery', exact: true })
      await expect(link).toBeVisible()
      await expect(row.getByText('Bread and rolls', { exact: true })).toBeHidden()

      await filters.click()
      await page.getByRole('button', { name: selectionLabel, exact: true }).click()
      await row.getByRole('checkbox').check()
      await expect(page.getByRole('dialog')).toBeHidden()
      await expectNoSidewaysScroll(page)
    })
  }

  test('returns from a booking to the second page on a phone', async ({ page, context }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await context.grantPermissions(['clipboard-read', 'clipboard-write'])
    await page.route('**/v1/transactions/*', async (route) => {
      const response = await route.fetch()
      await route.fulfill({
        response,
        json: { ...(await response.json()), counterparty_iban: 'DE89370400440532013000' },
      })
    })
    await page.goto('/en-US/transactions?from=2000-01-01')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await page.getByRole('button', { name: 'Load more' }).click()
    await expect(rows).toHaveCount(60)
    const last = rows.last().getByRole('link').first()
    await last.scrollIntoViewIfNeeded()
    await last.focus()
    const top = await page.evaluate(() => window.scrollY)
    await last.press('Enter')
    await expect(page).toHaveURL(/transactions\/[0-9a-f-]+$/)
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.getByRole('button', { name: /Copy.*Counterparty IBAN/ }).click()
    await expect(page.getByRole('button', { name: /Copied/ })).toBeVisible()
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe('DE89370400440532013000')
    await expectNoSidewaysScroll(page)
    await page.goBack()
    await expect(page).toHaveURL('/en-US/transactions?from=2000-01-01')
    await expect(rows).toHaveCount(60)
    await expect(last).toBeFocused()
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(top)
  })

  test('closes a booking panel and restores the filtered row', async ({ page }) => {
    await page.goto('/en-US/transactions?q=Corner')
    const row = page.getByRole('link', { name: /Corner Bakery/ }).first()
    await row.click()
    const panel = page.getByRole('dialog', { name: 'Corner Bakery' })
    await expect(panel).toBeVisible()
    await panel.getByRole('button', { name: 'Close', exact: true }).click()
    await expect(page).toHaveURL('/en-US/transactions?q=Corner')
    await expect(row).toBeFocused()
  })

  test('opens a pending transaction after reload', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await page.getByRole('link', { name: 'Night Cinema' }).click()
    await expect(page).toHaveURL(/transactions\/pending\/[0-9a-f-]+$/)
    await expect(page.getByRole('dialog', { name: 'Night Cinema' })).toBeVisible()
    await page.reload()
    await expect(page.getByRole('dialog', { name: 'Night Cinema' }).getByText('Two tickets')).toBeVisible()
    await page.getByRole('button', { name: 'Close', exact: true }).click()
    await expect(page).toHaveURL('/en-US/transactions')
  })

  test('keeps a month in the URL and offers custom dates under filters', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await expect(page.getByRole('checkbox', { name: /Select all shown/ })).toHaveCount(0)
    await expect(page.getByLabel('From', { exact: true })).toHaveCount(0)
    const month = page.getByRole('combobox', { name: 'Month', exact: true })
    await month.selectOption({ index: 1 })
    await expect(page).toHaveURL(/from=\d{4}-\d{2}-01.*to=/)
    const selected = await month.inputValue()
    await page.reload()
    await expect(month).toHaveValue(selected)
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByLabel('From', { exact: true }).fill('2024-02-15')
    await expect(month).toHaveValue('range')
  })

  test('counts a split day once after loading the next page', async ({ page, request }) => {
    await mock(request, 'split-day')
    await page.goto('/en-US/transactions')
    const list = page.getByRole('list', { name: 'Booked' })
    await list.waitFor()
    await expect(list.getByRole('heading', { level: 3 })).toHaveCount(50)
    const header = list.getByRole('heading', { level: 3 }).nth(49)
    await expect(header).toContainText('€9.00')
    await expect(header).not.toContainText('$5.00')
    const original = await header.textContent()
    await page.getByRole('button', { name: 'Load more' }).click()
    await expect(list.getByRole('heading', { level: 3 })).toHaveCount(59)
    expect(await header.textContent()).toBe(original)
    await expect(list.getByRole('listitem').nth(50)).toContainText('$5.00')
  })

  test('filters the transactions through the address and loads more', async ({ page, request }) => {
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(50)
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Load more' }).click()
    await expect(rows).toHaveCount(60)
    await page.getByLabel('Search name or purpose').fill('bakery')
    await expect(page).toHaveURL('/en-US/transactions?q=bakery')
    await expect(rows).toHaveCount(10)
    await page.reload()
    await expect(page.getByLabel('Search name or purpose')).toHaveValue('bakery')
    await page.getByRole('combobox', { name: 'Account' }).selectOption({ label: 'Joint account' })
    await expect(page).toHaveURL(/account_id=/)
    await expect(page.getByText('No transaction matches')).toBeVisible()
    await page.getByRole('button', { name: 'Clear filters' }).first().click()
    await expect(rows).toHaveCount(50)
    // A change on the server arrives through the events.
    await mock(request, 'new-transaction')
    await expect(page.getByText('Flower Stall', { exact: true })).toBeVisible()
  })

  test.describe('when a category review request fails once', () => {
    test.use({ allowStatuses: [401, 500] })
    test('retries a failed read without offering review on an empty result', async ({ page }) => {
      let fail = true
      await page.route('**/v1/category-review', (route) =>
        fail
          ? route.fulfill({
              status: 500,
              contentType: 'application/problem+json',
              json: { status: 500, code: 'internal', title: 'Error' },
            })
          : route.fulfill({ json: { category_ids: [] } }),
      )
      await page.goto('/en-US/transactions')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      fail = false
      await retry.click()
      await expect(retry).toBeHidden()
      await expect(page.getByRole('button', { name: 'Review transactions' })).toBeHidden()
    })
    test('reviews older bookings and moves only a chosen gift', async ({ page }) => {
      await page.setViewportSize({ width: 360, height: 800 })
      let offer = true
      let fail = true
      const gift = categoryId(personalSpace.id, 8)
      await page.route('**/v1/category-review', (route) =>
        route.fulfill({ json: { category_ids: offer ? [gift] : [] } }),
      )
      await page.route('**/v1/category-review/acknowledge', (route) => {
        if (fail) {
          fail = false
          return route.fulfill({
            status: 500,
            contentType: 'application/problem+json',
            json: { status: 500, code: 'internal', title: 'Error' },
          })
        }
        offer = false
        return route.fulfill({ status: 204 })
      })
      await page.goto('/en-US/transactions?q=Corner')
      const dialog = page.getByRole('dialog')
      await page
        .getByRole('button', { name: /^Category: Choose category Corner Bakery/ })
        .first()
        .click()
      await dialog.getByRole('combobox', { name: 'Category' }).selectOption({ label: 'Gifts' })
      await dialog.getByRole('button', { name: 'Save category' }).click()
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      const start = page.getByRole('button', { name: 'Review transactions' })
      await start.press('Enter')
      await expect(page.getByText('Something went wrong on the server. Try again later.')).toBeVisible()
      await expect(start).toBeEnabled()
      await start.click()
      const link = page.getByRole('button', { name: /Personal.*Gifts/ })
      await link.click()
      await expect(page).toHaveURL(new RegExp('space_id=' + personalSpace.id + '&category_id=' + gift + '$'))
      await expectNoSidewaysScroll(page)
      await page
        .getByRole('button', { name: /^Category: Gifts Corner Bakery/ })
        .first()
        .click()
      await dialog.getByRole('combobox', { name: 'Category' }).selectOption({ label: 'Donations' })
      await dialog.getByRole('button', { name: 'Save category' }).click()
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(link).toBeVisible()
      await page.goto('/en-US/transactions')
      await expect(page.getByRole('button', { name: /^Category: Donations Corner Bakery/ })).toHaveCount(1)
      await expect(start).toBeHidden()
    })
  })
  test('dismisses the category review across reloads', async ({ page }) => {
    let offer = true
    await page.route('**/v1/category-review', (route) =>
      route.fulfill({ json: { category_ids: offer ? [categoryId(personalSpace.id, 8)] : [] } }),
    )
    await page.route('**/v1/category-review/acknowledge', (route) => {
      offer = false
      return route.fulfill({ status: 204 })
    })
    await page.goto('/en-US/transactions')
    const dismiss = page.getByRole('button', { name: 'Dismiss', exact: true })
    await dismiss.click()
    await expect(dismiss).toBeHidden()
    await page.reload()
    await expect(page.getByRole('heading', { name: 'Transactions', exact: true })).toBeVisible()
    await expect(dismiss).toBeHidden()
  })

  test('offers a starter rule for an English custom category in German with no rules', async ({ page }) => {
    const item = {
      id: categoryId(personalSpace.id, 9),
      space_id: personalSpace.id,
      kind: 'spending',
      parent_id: null,
      key: null,
      name: 'Donations',
    }
    await page.route('**/v1/categories?*', (route) =>
      route.fulfill({ json: { items: [item], next_cursor: null } }),
    )
    await page.route('**/v1/category-rules?*', (route) =>
      route.fulfill({ json: { items: [], next_cursor: null } }),
    )
    await page.goto('/de-DE/rules')
    await page.getByRole('button', { name: /Beispiel.* für neue Regeln/ }).click()
    await expect(page.getByRole('button', { name: /Beispiel öffnen.*Donations/ })).toBeVisible()
    await expect(page.getByText(/Spendenquittung/)).toBeVisible()
  })

  test('previews a starter rule before activation', async ({ page, request }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.goto('/en-US/rules')
    await page.getByRole('button', { name: /example.* for new rules/ }).press('Enter')
    const example = page.getByRole('button', { name: /Try example.*Food delivery/ })
    await expect(example).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await example.click()
    const dialog = page.getByRole('dialog')
    const save = dialog.getByRole('button', { name: 'Save' })
    await expect(save).toBeDisabled()
    await expect(save).toBeEnabled()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toBeHidden()
    await expect(example).toBeFocused()
    await example.click()
    await expect(save).toBeDisabled()
    await expect(save).toBeEnabled()
    await dialog.getByLabel('Name contains').fill('Corner Bakery')
    await expect(save).toBeDisabled()
    await save.click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({
      category_id: categoryId(personalSpace.id, 7),
      counterparty: 'Corner Bakery',
      direction: 'both',
    })
  })
  test('searches eleven categories in the German dialog with the keyboard', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.route('**/v1/categories?*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.items.push({
        id: categoryId(personalSpace.id, 10),
        space_id: personalSpace.id,
        kind: 'spending',
        name: 'Bücher',
        key: null,
        parent_id: null,
      })
      await route.fulfill({ response, json: data })
    })
    await page.goto('/de-DE/transactions')
    await page
      .getByRole('button', { name: /^Kategorie: Kategorie wählen Corner Bakery/ })
      .first()
      .click()
    const field = page.getByRole('dialog').getByRole('combobox', { name: 'Kategorie' })
    await expect(field).toHaveAttribute('placeholder', 'Option suchen')
    await field.click()
    await field.fill('xyz')
    await expect(page.getByRole('status').filter({ hasText: 'Keine passende Option.' })).toBeVisible()
    await field.fill('bucher')
    await expect(page.getByRole('option', { name: 'Bücher' })).toBeVisible()
    await field.press('ArrowDown')
    await field.press('Enter')
    await expect(field).toHaveValue('Bücher')
    await expectNoSidewaysScroll(page)
  })

  test('corrects a category and makes a rule of it', async ({ page, request }) => {
    await page.goto('/en-US/transactions')
    await page
      .getByRole('button', { name: /^Category: Choose category Corner Bakery/ })
      .first()
      .click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('combobox', { name: 'Category' }).getByRole('option')).toHaveCount(10)
    await expect(dialog.getByRole('combobox', { name: 'Category' })).toHaveAccessibleDescription(
      'Not sorted: no rule matches.',
    )
    await expectAccessible(page)
    await dialog.getByRole('combobox', { name: 'Category' }).selectOption({ label: 'Living › Groceries' })
    await dialog.getByRole('button', { name: 'Save category' }).click()
    await expect(dialog).toContainText('Create a rule too?')
    await dialog.getByRole('button', { name: 'Create rule' }).click()
    await expect(dialog.getByLabel('Name contains')).toHaveValue('Corner Bakery')
    await expect(dialog.getByRole('button', { name: 'Expenses' })).toHaveAttribute('aria-pressed', 'true')
    await expect(dialog.getByRole('status')).toContainText('10 transactions match')
    await expect(dialog.getByRole('status')).toContainText('9 change')
    await expectAccessible(page)
    await dialog.getByLabel('Amount from').fill('5,50')
    await expect(dialog.getByRole('status')).toContainText('Checking transactions')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({
      counterparty: 'Corner Bakery',
      amount_min: '5.50',
      direction: 'cost',
      priority: 100,
    })
    await expect(
      page.getByRole('button', { name: /^Category: Living › Groceries Corner Bakery/ }),
    ).toHaveCount(1)
  })

  test('ties the missing category of a rule to its select', async ({ page }) => {
    await page.goto('/en-US/rules')
    await page.getByRole('button', { name: 'Create rule' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Save' }).click()
    const select = dialog.getByRole('combobox', { name: 'Sort into' })
    await expect(select).toHaveAttribute('aria-invalid', 'true')
    await expect(select).toHaveAccessibleDescription('Choose a category.')
    await expectAccessible(page)
  })

  test.describe('when the categories do not load', () => {
    test.use({ allowStatuses: [401, 500] })

    test('says so on the button of a transaction', async ({ page }) => {
      await page.route(/\/v1\/categories/, (route) => route.fulfill({ status: 500, json: {} }))
      await page.goto('/en-US/transactions')
      await expect(page.getByRole('button', { name: /^Category: Not loaded/ }).first()).toBeVisible()
    })
  })

  test('accepts and dismisses a suggestion', async ({ page, request }) => {
    await mock(request, 'suggest')
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('main').getByRole('listitem').filter({ hasText: 'AI suggests:' })
    await expect(rows).toHaveCount(2)
    await expect(rows.first()).toContainText('AI suggests: Living › Groceries')
    await expectAccessible(page)

    await rows
      .first()
      .getByRole('button', { name: /^Accept the suggestion for Corner Bakery, / })
      .click()
    await expect(rows).toHaveCount(1)
    expect(await sent(request)).toEqual({ category_id: expect.any(String) })
    // The buttons are gone, so the category of the row has the focus.
    await expect(
      page.getByRole('button', { name: /^Category: Living › Groceries Corner Bakery/ }),
    ).toBeFocused()

    await rows.getByRole('button', { name: /^Dismiss the suggestion for Corner Bakery, / }).click()
    await expect(rows).toHaveCount(0)
    await expect(page.getByText('The suggestion is dismissed.')).toBeVisible()
  })

  // The list behind a figure has its own reads and no category button.
  test('dismisses a suggestion behind a figure', async ({ page, request }) => {
    await mock(request, 'suggest')
    // No live event: the list has to be read again because of the choice itself.
    await page.route(/\/v1\/events/, (route) => route.fulfill({ status: 204 }))
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending')
    const row = page.getByRole('main').getByRole('listitem').filter({ hasText: 'Corner Bakery' })
    await row.getByRole('button', { name: /^Dismiss the suggestion for Corner Bakery, / }).click()
    await expect(row).not.toContainText('AI suggests:')
    await expect(row).toBeFocused()
    await expectAccessible(page)
  })

  test('keeps the focus when an accepted suggestion leaves the list', async ({ page, request }) => {
    await mock(request, 'suggest')
    await page.route(/\/v1\/events/, (route) => route.fulfill({ status: 204 }))
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending&unsorted=true')
    const list = page.getByRole('main').getByRole('list')
    const accept = page.getByRole('button', { name: /^Accept the suggestion for Corner Bakery, / })
    await expect(accept).toHaveCount(2)

    await accept.first().click()
    await expect(accept).toHaveCount(1)
    await expect(list).toBeFocused()
  })

  for (const [language, label, waiting, success] of [
    ['en-US', 'Test selected model', 'You confirmed. Waiting for the other members.', 'Both tests passed.'],
    [
      'de-DE',
      'Ausgewähltes Modell testen',
      'Du hast zugestimmt. Die Zustimmung der anderen Mitglieder fehlt noch.',
      'Beide Tests waren erfolgreich.',
    ],
  ] as const) {
    test(
      'discloses a private provider without an operator model in ' + language,
      async ({ page, request }) => {
        await mock(request, 'own-models')
        await page.goto('/' + language + '/settings?tab=ai')
        await page
          .getByRole('button', { name: language === 'de-DE' ? 'Haushalt' : 'Household', exact: true })
          .click()
        await expect(page.getByText(waiting).first()).toBeVisible()
        await expect(
          page.getByRole('link', { name: language === 'de-DE' ? 'Link zu KI' : 'Link to AI', exact: true }),
        ).toBeAttached()
        await expect(page.getByText('https://ai.example.com/v1', { exact: false }).first()).toBeVisible()
        await page.getByRole('button', { name: label }).first().click()
        await expect(page.getByText(success)).toBeVisible()
        expect(await sent(request)).toMatchObject({ action: 'selected', model: 'small' })
      },
    )
  }
  test('keeps both model choices side by side on phones', async ({ page, request }) => {
    await mock(request, 'operator-model')
    await page.goto('/en-US/settings?tab=ai')
    for (const scope of ['Personal', 'Household']) {
      await page.getByRole('button', { name: scope, exact: true }).click()
      const title = scope === 'Personal' ? 'Use AI for my personal area' : 'Use AI for the household Home'
      await expect(page.getByRole('heading', { name: title })).toBeVisible()
      for (const width of [360, 390]) {
        await page.setViewportSize({ width, height: 844 })
        const operator = page.getByRole('heading', { name: 'Operator model' })
        const own = page.getByRole('heading', { name: 'Your own model' })
        await expect(operator).toBeVisible()
        await expect(own).toBeVisible()
        const left = await operator.boundingBox()
        const right = await own.boundingBox()
        expect(right!.x).toBeGreaterThan(left!.x + left!.width)
        expect(Math.abs(right!.y - left!.y)).toBeLessThan(12)
        await expectNoSidewaysScroll(page)
      }
    }
  })

  test('keeps a refused threshold through refetch and renews household consent', async ({
    page,
    request,
    allowStatuses,
  }) => {
    await mock(request, 'operator-model')
    await page.goto('/en-US/settings?tab=ai')
    const slider = page.getByRole('slider')
    await expect(slider).toHaveValue('95')
    await slider.press('ArrowLeft')
    allowStatuses.push(503)
    await page.route(
      '**/v1/spaces/*/ai',
      (route) =>
        route.fulfill({
          status: 503,
          contentType: 'application/problem+json',
          json: { status: 503, code: 'unavailable' },
        }),
      { times: 1 },
    )
    const save = page.getByRole('button', { name: 'Save', exact: true })
    const refetch = page.waitForResponse((r) => r.url().endsWith('/v1/ai') && r.ok())
    await save.click()
    await refetch
    await expect(slider).toHaveValue('94')
    await save.click()
    await expect(save).toBeHidden()
    await page.reload()
    await expect(slider).toHaveValue('94')
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    const approve = async (threshold: string) => {
      await expect(slider).toBeHidden()
      await page.getByRole('switch', { name: 'Recipient' }).click()
      const consent = page.getByRole('dialog')
      await expect(consent).toContainText(threshold + '%')
      await consent.getByRole('button', { name: 'Confirm recipient and enable' }).click()
      await expect(page.getByText('You confirmed. Waiting for the other members.').first()).toBeVisible()
      await expect(slider).toBeHidden()
      await mock(request, 'member-approves')
      await page.reload()
      await expect(slider).toHaveValue(threshold)
    }
    await approve('95')
    await slider.press('ArrowRight')
    await save.click()
    await approve('96')
    await slider.press('Home')
    const automatic = page.getByRole('switch', { name: 'Apply categories automatically' })
    await automatic.click()
    await expect(slider).toBeHidden()
    await save.click()
    await expect(automatic).toBeHidden()
    for (const member of [1, 2]) {
      await page.getByRole('switch', { name: 'Recipient' }).click()
      const consent = page.getByRole('dialog')
      await expect(consent).toContainText('assign categories automatically at a score of 0% or higher')
      await consent.getByRole('button', { name: 'Confirm recipient and enable' }).click()
      if (member === 1) {
        await expect(page.getByText('You confirmed. Waiting for the other members.').first()).toBeVisible()
        await expect(automatic).toBeHidden()
        await mock(request, 'other-member')
        await page.reload()
      }
    }
    await expect(automatic).toBeVisible()
    await expect(automatic).not.toBeChecked()
    await automatic.click()
    await expect(slider).toHaveValue('0')
    await save.click()
    await expect(save).toBeHidden()
    await page.reload()
    await expect(slider).toHaveValue('0')
    await page.getByRole('button', { name: 'Personal', exact: true }).click()
    await expect(slider).toHaveValue('94')
    await expectAccessible(page)
  })

  test('can remove an unreadable key while the other area remains available', async ({ page, request }) => {
    await mock(request, 'unreadable-key')
    await page.goto('/en-US/settings?tab=ai')
    const warning = page.getByText('Cashflut cannot read the saved key.', { exact: false })
    await expect(warning).toBeVisible()
    await warning.locator('..').getByRole('button', { name: 'Remove model' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove model' }).click()
    await expect(page.getByText('Settings updated.').first()).toBeVisible()
    await expect(warning).toHaveCount(0)
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(page.getByText('You confirmed. Waiting for the other members.')).toBeVisible()
  })
  test('requires a choice when both areas can answer', async ({ page, request }) => {
    await mock(request, 'both-models')
    await page.goto('/en-US/questions')
    const area = page.getByLabel('Area for this question')
    await expect(area).toHaveValue('')
    await expect(page.getByLabel('Your question')).toBeDisabled()
    await area.selectOption({ index: 2 })
    await page.getByLabel('Your question').fill('What did groceries cost?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'What did groceries cost?' })).toBeVisible()
    expect(await sent(request)).toMatchObject({ space_id: householdSpace.id })
  })

  test('switches the suggestions on for both areas and shows the use', async ({ page, request }) => {
    await page.goto('/en-US/settings?tab=ai')
    const personal = page.getByRole('switch', { name: 'Use AI for my personal area' })
    const home = page.getByRole('switch', { name: 'Use AI for the household Home' })
    await expect(page.getByText('Model: example-model')).toBeVisible()
    await expect(page.getByText('50,000 of 200,000 tokens used today')).toBeVisible()
    await personal.click()
    await expect(personal).toBeChecked()
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(home).toHaveAccessibleDescription(
      'This applies to all members. Questions read the household accounts only while this is on.',
    )
    await home.click()
    await expect(home).toBeChecked()
    expect(await sent(request)).toEqual({ enabled: true })
    await expectAccessible(page)
  })

  test('says that no model is set up and lets a switch be switched off', async ({ page, request }) => {
    await mock(request, 'no-model')
    await page.goto('/en-US/settings?tab=ai')
    await expect(page.getByText('The operator of this installation has set up no model.')).toBeVisible()
    const personal = page.getByRole('switch', { name: 'Use AI for my personal area' })
    const home = page.getByRole('switch', { name: 'Use AI for the household Home' })
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(home).toBeDisabled()
    await page.getByRole('button', { name: 'Personal', exact: true }).click()
    await expect(page.getByText('tokens used today')).toHaveCount(0)
    await expectAccessible(page)
    await personal.click()
    await expect(personal).not.toBeChecked()
    await expect(personal).toBeDisabled()
  })

  test('asks a question, shows the figures behind it and deletes the conversation', async ({
    page,
    request,
  }) => {
    await mock(request, 'ask-on')
    await page.goto('/en-US/questions')
    await expect(page.getByText('No question yet')).toBeVisible()
    await expectAccessible(page)
    await page.getByLabel('Your question').fill('What did groceries cost?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'What did groceries cost?' })).toBeVisible()
    await expect(page.getByText(/You spent €412\.30 on Groceries in \w+ \d{4}\./)).toBeVisible()
    await expect(page.getByRole('heading', { level: 3, name: 'Sums by category' })).toBeVisible()
    await expectAccessible(page)

    await page.getByLabel('A further question').fill('And the month before?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByRole('heading', { level: 2, name: 'And the month before?' })).toBeVisible()

    await page.getByRole('link', { name: 'Groceries: €412.30. Show the transactions.' }).first().click()
    await expect(page).toHaveURL(/statistics\/transactions\?view=person&currency=EUR&figure=spending/)
    await page.goBack()

    await page.getByRole('button', { name: 'Delete conversation' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete conversation' }).click()
    await expect(page.getByText('No question yet')).toBeVisible()
  })

  test('shows the tables alone and names why a question failed', async ({ page, request }) => {
    await mock(request, 'no-sentence')
    await page.goto('/en-US/questions')
    await page.getByLabel('Your question').fill('What did groceries cost?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('There is no sentence for this question.')).toBeVisible()
    await expect(page.getByRole('link', { name: /^Groceries: €412\.30/ })).toBeVisible()
    await mock(request, 'failed')
    await page.getByLabel('A further question').fill('And now?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('The model has used up its budget for today.')).toBeVisible()
    await expectAccessible(page)
  })

  test('says that the contracts of an old answer leave the household out', async ({ page, request }) => {
    await mock(request, 'limited')
    await page.goto('/en-US/questions')
    await page.getByLabel('Your question').fill('What are my fixed costs?')
    await page.getByRole('button', { name: 'Ask', exact: true }).click()
    await expect(page.getByText('My figures · Personal accounts only')).toBeVisible()
  })

  test('says that questions are switched off and leads to the settings', async ({ page }) => {
    await page.goto('/en-US/questions')
    await expect(page.getByText('Enable a model for an area in settings')).toBeVisible()
    await expect(page.getByLabel('Your question')).toBeDisabled()
    await expectAccessible(page)
    await page.getByRole('link', { name: 'Open the settings' }).click()
    await expect(page).toHaveURL(/\/settings\?tab=ai$/)
  })

  test('takes a manual value back', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await page
      .getByRole('button', { name: /^Category: Mobility Bike Workshop/ })
      .first()
      .click()
    await page.getByRole('dialog').getByRole('button', { name: 'Sort automatically again' }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
    await expect(page.getByRole('button', { name: /^Category: Mobility Bike Workshop/ })).toHaveCount(7)
  })

  test('filters the transactions by Unsorted and keeps it in the address', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    const filter = page.getByRole('combobox', { name: 'Category' })
    await filter.click()
    await filter.fill('unsort')
    await expect(page.getByRole('option', { name: 'Unsorted' })).toBeVisible()
    await filter.press('ArrowDown')
    await filter.press('Enter')
    await expect(page).toHaveURL('/en-US/transactions?unsorted=true')
    // A pending entry has no category, so it is not among the unsorted ones.
    await expect(page.getByText('Night Cinema')).toHaveCount(0)
    await expect(
      page.getByRole('main').getByRole('listitem').filter({ hasText: 'Green Grocer' }),
    ).toHaveCount(0)
    await page.reload()
    await expect(filter).toHaveValue('Unsorted')
    await filter.click()
    await filter.fill('Home: Living')
    await page.getByRole('option', { name: 'Home: Living', exact: true }).click()
    await expect(page).toHaveURL(/\?category_id=/)
    await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(10)
    // A category of the household stays with its area and goes with another one.
    const area = page.getByRole('combobox', { name: 'Area' })
    await area.selectOption({ label: 'Home' })
    await expect(page).toHaveURL(/category_id=/)
    await area.selectOption({ label: 'Personal' })
    await expect(page).not.toHaveURL(/category_id=/)
    await expect(page).toHaveURL(/space_id=/)
    await expect(filter).toHaveValue('All categories')
    await expect(page.getByRole('main').getByRole('listitem').first()).toBeVisible()
  })

  test.describe('a category in use', () => {
    test.use({ allowStatuses: [401, 409] })
    test('is deleted only with a replacement', async ({ page }) => {
      await page.goto('/en-US/categories')
      await expectAccessible(page)
      await page.getByRole('button', { name: /^Mobility/ }).click()
      await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('button', { name: 'Delete category' }).click()
      await expect(dialog.getByRole('alert')).toContainText('Choose a category that takes over.')
      await expectAccessible(page)
      await dialog
        .getByRole('combobox', { name: 'Category that takes over' })
        .selectOption('01970000-0000-7000-8000-000000000205')
      await dialog.getByRole('button', { name: 'Delete category' }).click()
      await expect(dialog).toBeHidden()
      await expect(page.getByRole('heading', { level: 3, name: /^Mobility/ })).toHaveCount(0)
    })
  })

  test('adds, renames and resets a category of the household', async ({ page }) => {
    await page.goto('/en-US/categories')
    await page.getByRole('combobox', { name: 'Area' }).selectOption({ label: 'Home' })
    await expect(page).toHaveURL(/\?space=/)
    await expect(
      page.getByRole('heading', { level: 3, name: /Transfers between household accounts/ }),
    ).toBeVisible()
    await page.getByRole('button', { name: /^Health/ }).click()
    await page.getByRole('button', { name: 'Add subcategory' }).click()
    await page.getByRole('dialog').getByLabel('Name').fill('Pharmacy')
    await page.getByRole('dialog').getByRole('button', { name: 'Create category' }).click()
    await page.getByRole('button', { name: /^Health/ }).press('Enter')
    await page.getByRole('button', { name: 'Violet', exact: true }).click()
    await page.getByRole('button', { name: 'Sun', exact: true }).click()
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await page.reload()
    await page.getByRole('button', { name: /^Health/ }).click()
    await expect(page.getByRole('button', { name: 'Violet', exact: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(page.getByRole('button', { name: 'Sun', exact: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(page.getByRole('button', { name: 'Rename Pharmacy' })).toBeVisible()
    await page.getByRole('button', { name: 'Rename Pharmacy' }).click()
    await expect(page.getByText('The main category sets the color and icon.')).toBeVisible()
    await expect(page.getByRole('button', { name: 'Violet' })).toHaveCount(0)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: /^Health/ }).click()
    await page.getByRole('dialog').getByLabel('Name').fill('Body')
    await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click()
    await page.getByRole('button', { name: /^Body/ }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Use the standard name' }).click()
    await expect(page.getByRole('heading', { level: 3, name: /^Health/ })).toBeVisible()
  })

  test('lists, changes and deletes rules', async ({ page, request }) => {
    await page.goto('/de-DE/rules')
    const row = page.getByRole('main').getByRole('listitem').getByRole('button')
    await expect(row).toHaveText(/Lebensmittel.*Name enthält „Green Grocer“.*ab 5\s€/)
    await expectAccessible(page)
    await row.press('Enter')
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('Betrag ab')).toHaveValue('5')
    await expect(dialog.getByRole('button', { name: 'Beides' })).toHaveAttribute('aria-pressed', 'true')
    await expect(dialog.getByLabel('Priorität')).toBeHidden()
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(row).toBeFocused()
    await row.click()
    await dialog.getByRole('button', { name: 'IBAN, Branche und Priorität' }).click()
    await dialog.getByLabel('Priorität').fill('0')
    await dialog.getByRole('button', { name: 'Speichern' }).click()
    await expect(dialog.getByText('Gib eine ganze Zahl von 1 bis 1000 ein.')).toBeVisible()
    await expectAccessible(page)
    await dialog.getByLabel('Priorität').fill('10')
    await dialog.getByRole('button', { name: 'Speichern' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).priority).toBe(10)
    await row.click()
    // A priority of its own is no default, so its section is open.
    await expect(dialog.getByLabel('Priorität')).toHaveValue('10')
    await dialog.getByRole('button', { name: 'Löschen' }).click()
    const confirm = page.getByRole('alertdialog')
    await confirm.getByRole('button', { name: 'Abbrechen' }).click()
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Löschen' }).click()
    await confirm.getByRole('button', { name: 'Löschen' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByText('Noch keine Regeln')).toBeVisible()
  })

  test('keeps the original person revision after a picture change in a second session', async ({
    page,
    browser,
    allowStatuses,
  }) => {
    allowStatuses.push(400)
    await page.goto('/en-US/household')
    await page.getByRole('button', { name: 'More', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Add person' }).click()
    const dialog = page.getByRole('dialog')
    const name = dialog.getByLabel('Name', { exact: true })
    await name.fill('Robin')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await page.getByRole('button', { name: /Robin.*without sign-in/i }).click()
    await name.fill('Local draft')
    const other = await browser.newContext()
    try {
      await signIn(other)
      const second = await other.newPage()
      await second.goto(appOrigin + '/en-US/household')
      await second.getByRole('button', { name: /Robin.*without sign-in/i }).click()
      const editor = second.getByRole('dialog')
      await editor.getByLabel('Name', { exact: true }).fill('New name')
      await editor.getByRole('button', { name: 'Save' }).click()
      await expect(editor).toBeHidden()
      await dialog
        .getByLabel('Upload a picture')
        .setInputFiles({ name: 'picture.png', mimeType: 'image/png', buffer: await dialog.screenshot() })
      await expect(dialog.getByRole('button', { name: /Remove picture/ })).toBeVisible()
      await dialog.getByRole('button', { name: 'Save' }).click()
      await expect(dialog.getByRole('alert')).toContainText('Check it and try again')
      await expect(name).toHaveValue('Local draft')
      await second.reload()
      await expect(second.getByRole('button', { name: /New name.*without sign-in/i })).toBeVisible()
    } finally {
      await other.close()
    }
  })

  for (const history of [false, true]) {
    test(
      'retries a delayed ' + (history ? 'invitation history' : 'account list for shares'),
      async ({ page, allowStatuses }) => {
        allowStatuses.push(503)
        const hold = Promise.withResolvers<boolean>()
        await page.route(
          history ? '**/v1/households/*/invitations*' : '**/v1/accounts?*',
          async (route) => {
            await hold.promise
            await route.fulfill({
              status: 503,
              contentType: 'application/problem+json',
              json: { status: 503, code: 'unavailable' },
            })
          },
          { times: 1 },
        )
        await page.goto(history ? '/en-US/household' : '/en-US/accounts/' + joint)
        if (history) {
          await page.getByRole('button', { name: 'More', exact: true }).click()
          await page.getByRole('menuitem', { name: 'Invitations sent' }).click()
        }
        const surface = history ? page.getByRole('dialog') : page.getByRole('main')
        await expect(surface.getByRole('status').filter({ hasText: 'Loading' }).first()).toBeVisible()
        await expect(surface.getByText(/Nobody is invited/)).toHaveCount(0)
        hold.resolve(true)
        const retry = surface.getByRole('button', { name: 'Try again' })
        await expect(retry).toBeVisible()
        await expect(surface.getByText(/Nobody is invited/)).toHaveCount(0)
        await retry.click()
        if (history) await expect(surface.getByText(/sam@example/)).toBeVisible()
        else {
          await surface.getByRole('button', { name: 'Change shares' }).click()
          await expect(page.getByRole('dialog').getByLabel('Share of Alex in percent')).toBeVisible()
        }
      },
    )
  }

  test('adds and removes a household entry without signing in another user', async ({ page }) => {
    await page.goto('/en-US/household')
    await page.getByRole('button', { name: 'More', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Add person' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name', { exact: true }).fill('Robin')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('term').filter({ hasText: 'Robin (without sign-in)' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: /Robin.*without sign-in/i }).click()
    await page.getByRole('button', { name: 'Remove person' }).click()
    await dialog.getByRole('button', { name: 'Remove person' }).click()
    await expect(page.getByRole('button', { name: 'Remove person' })).toHaveCount(0)
  })

  for (const german of [false, true]) {
    const locale = german ? 'de-DE' : 'en-US'
    for (const reassign of [false, true]) {
      test(`removes a household allocation in ${locale} with reassignment ${reassign}`, async ({
        page,
        request,
      }) => {
        await page.goto('/' + locale + '/household')
        await page.getByRole('button', { name: german ? 'Mehr' : 'More', exact: true }).click()
        await page.getByRole('menuitem', { name: german ? 'Person hinzufügen' : 'Add person' }).click()
        const dialog = page.getByRole('dialog')
        await dialog.getByLabel('Name', { exact: true }).fill('Robin')
        await dialog.getByRole('button', { name: german ? 'Speichern' : 'Save' }).click()
        await expect(dialog).toBeHidden()
        await mock(request, 'allocated-entry')
        await page.reload()
        await page.getByRole('button', { name: /Robin/ }).click()
        const remove = german ? 'Person entfernen' : 'Remove person'
        await page.getByRole('button', { name: remove }).click()
        const share = dialog.getByRole('combobox', { name: /Joint account.*20/ })
        await expect(share).toHaveValue('')
        if (reassign) await share.selectOption({ label: 'Alex' })
        await dialog.getByRole('button', { name: remove }).click()
        await expect(dialog).toBeHidden()
        expect((await sent(request)).allocations).toEqual([
          { account_id: joint, percent: '20.00', ...(reassign ? { user_id: alex.user_id } : {}) },
        ])
      })
    }
  }

  test('registers a contribution, reviews its category and links income and invitation', async ({
    page,
    request,
  }) => {
    await page.goto('/en-US/household')
    await page.getByRole('button', { name: 'More', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Add person' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name', { exact: true }).fill('Robin')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await page.getByRole('button', { name: 'Invite person' }).click()
    const claim = page.getByLabel('Link invitation to')
    const person = await claim.selectOption({ label: 'Robin' })
    await page.getByLabel('Email address').fill('robin@example.com')
    await page.getByRole('button', { name: 'Invite' }).click()
    await expect(page.getByText('No email is sent.')).toBeVisible()
    expect(await sent(request)).toMatchObject({ person_id: person[0] })

    await page.goto('/en-US/transactions')
    await page.getByRole('button', { name: 'Register IBAN' }).click()
    await dialog.getByRole('button', { name: 'Register IBAN' }).click()
    await expect(page.getByText(/Payment matched to Robin/)).toBeVisible()
    await expect(page.getByText(/To count this payment/)).toBeVisible()
    expect(await sent(request)).toMatchObject({ transaction_id: expect.any(String), ibans: [] })
    await page
      .getByRole('button', { name: /^Category: Living › Groceries Green Grocer/ })
      .first()
      .click()
    await dialog.getByRole('combobox', { name: 'Category' }).fill('Contributions')
    await page.getByRole('option', { name: 'Contributions of members' }).click()
    await dialog.getByRole('button', { name: 'Save category' }).click()
    await expect(page.getByText(/To count this payment/)).toBeHidden()

    await page.goto('/en-US/contracts')
    await page.getByRole('button', { name: 'Add', exact: true }).press('Enter')
    await page.getByRole('menuitem', { name: 'Add income' }).click()
    await dialog.getByLabel('Name', { exact: true }).fill('Rent')
    await dialog.getByLabel('Account', { exact: true }).selectOption({ label: 'Joint account' })
    await dialog.getByLabel('Contribution from').selectOption({ label: 'Robin (without sign-in)' })
    await dialog.getByLabel('Amount of one payment').fill('300')
    await dialog.getByLabel('First due date').fill('2027-01-15')
    await dialog.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ person_id: person[0] })

    await mock(request, 'claim-recipient')
    await page.goto('/de-DE/household')
    await page.getByRole('button', { name: 'Annehmen Home' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Home' })).toBeVisible()
    const member = page
      .getByRole('list', { name: 'Mitglieder', exact: true })
      .getByRole('listitem')
      .filter({ hasText: 'robin@example.com' })
    await expect(member).toBeVisible()
    await expect(member.getByRole('button')).toContainText('Robin')
    await expect(page.getByText('Robin (ohne Anmeldung)')).toHaveCount(0)
  })

  test('invites, withdraws and leaves the household', async ({ page }) => {
    await page.goto('/en-US/household')
    await page.getByRole('button', { name: 'Invite person' }).click()
    await page.getByLabel('Email address').fill('robin@example.com')
    await page.getByRole('button', { name: 'Invite' }).click()
    await expect(page.getByText('No email is sent.')).toBeVisible()
    await expectAccessible(page)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Withdraw robin@example.com' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Withdraw' }).click()
    await expect(page.getByRole('button', { name: 'Withdraw robin@example.com' })).toHaveCount(0)
    await page.getByRole('button', { name: 'More', exact: true }).click()
    await page.getByRole('menuitem', { name: 'Leave household' }).click()
    await expect(page.getByRole('alertdialog')).toContainText('the others no longer see them')
    await page.getByRole('alertdialog').getByRole('button', { name: 'Leave household' }).click()
    await expect(page.getByText('You are in no household')).toBeVisible()
  })

  test('creates a household and accepts an invitation in German', async ({ page, request }) => {
    await mock(request, 'no-household')
    await mock(request, 'invitation')
    await page.goto('/de-DE/accounts')
    await page.getByRole('link', { name: 'Auf der Seite Haushalt annehmen oder ablehnen' }).click()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Annehmen Flat share' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Flat share' })).toBeVisible()

    await mock(request, 'reset')
    await mock(request, 'no-household')
    await page.reload()
    await page.getByRole('button', { name: 'Haushalt anlegen' }).click()
    await page.getByRole('dialog').getByLabel('Name des Haushalts').fill('Zuhause')
    await page.getByRole('dialog').getByRole('button', { name: 'Haushalt anlegen' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Zuhause' })).toBeVisible()
  })

  test('keeps the language and query and uses only the chosen access', async ({ page, request }) => {
    await mock(request, 'accesses')
    await page.goto('/en-US/bank-access?country=AT&keep=yes')
    await expect(page).toHaveURL(/en-US\/connections\?country=AT&keep=yes/)
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    await expect(page.getByRole('combobox', { name: 'Country' })).toHaveCount(0)
    const lookup = page.waitForRequest('**/v1/banks?*')
    await page.getByRole('button', { name: 'Use access' }).last().click()
    expect(new URL((await lookup).url()).searchParams.get('bank_application_id')).toBe(sampleId(41))
    await page.getByRole('button', { name: 'Demo Bank' }).click()
    await expect(page.getByRole('switch', { name: 'Rücklagen' })).not.toBeChecked()
    await expect(page.getByRole('switch', { name: 'Gemeinschaftskonto' })).toHaveCount(0)
  })

  test('searches the virtual bank list without another request', async ({ page }) => {
    const requests: string[] = []
    page.on('request', (req) => {
      if (req.url().includes('/v1/banks?')) requests.push(req.url())
    })
    await page.goto('/en-US/connections?country=ZZ&keep=yes')
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    const country = page.getByLabel('Country', { exact: true })
    await expect(country).toHaveValue('DE')
    await expect(country.locator('option')).toHaveText(['Germany', 'Austria', 'France'])
    const bank = page.getByLabel('Bank', { exact: true }).and(page.getByRole('combobox'))
    await bank.click()
    const rows = page.getByRole('listbox').getByRole('option')
    await expect(rows.first()).toHaveText('Demo Bank')
    expect(await rows.count()).toBeLessThan(50)
    await expectAccessible(page)
    for (let i = 0; i < 36; i++) await bank.press('ArrowDown')
    await expect
      .poll(() =>
        bank.evaluate((el) =>
          Number(
            document
              .getElementById(el.getAttribute('aria-activedescendant') ?? '')
              ?.getAttribute('aria-posinset'),
          ),
        ),
      )
      .toBeGreaterThan(30)
    await bank.press('Escape')
    await expect(page.getByRole('listbox')).toBeHidden()
    await bank.press('ArrowDown')
    await expect(bank).toHaveAttribute('aria-activedescendant', /.+/)
    await bank.pressSequentially('missing')
    await expect(page.getByText('No bank matches your search.')).toBeVisible()
    await expectAccessible(page)
    await expect(bank).not.toHaveAttribute('aria-activedescendant')
    await bank.press('Escape')
    await expect(bank).toHaveAttribute('aria-expanded', 'false')
    await expect(bank).toHaveValue('missing')
    for (const input of ['münchen', 'MUENCHEN', 'munchen']) {
      await bank.fill(input)
      await expect(rows.first()).toHaveText('München Mitte')
      await expect(rows.last()).toHaveText('Sparbank München')
    }
    await bank.fill('stdt munchen')
    await expect(rows).toHaveCount(1)
    await bank.press('ArrowDown')
    await bank.press('Enter')
    await expect(bank).toHaveValue('München Stadtbank')
    expect(requests).toHaveLength(12)
    await bank.fill('edited')
    await page.getByRole('button', { name: 'Connect bank' }).click()
    await expect(page.getByText('Choose a bank first.')).toBeVisible()
    await country.selectOption('AT')
    await expect(bank).toHaveValue('')
    await expect(page.getByText('Choose a bank first.')).toBeHidden()
    await expect(page).toHaveURL(/country=AT&keep=yes/)
    await bank.click()
    await rows.first().click()
    await expect(bank).toHaveValue('Alpenbank')
    await country.selectOption('DE')
    await expect(bank).toHaveValue('')
    expect(requests).toHaveLength(13)
    await country.selectOption('AT')
    await expect(page).toHaveURL(/country=AT/)
    await page.reload()
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    await expect(country).toHaveValue('AT')
  })

  test('clears a bank removed by a catalog refresh', async ({ page }) => {
    const now = new Date()
    await page.clock.setFixedTime(now)
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    const bank = page.getByLabel('Bank', { exact: true }).and(page.getByRole('combobox'))
    await bank.click()
    await page.getByRole('option', { name: 'Demo Bank', exact: true }).click()
    await expect(bank).toHaveValue('Demo Bank')
    // Let the old list finish its exit animation before advancing the catalog clock.
    await expect(page.getByRole('listbox', { includeHidden: true })).toHaveCount(0)

    await page.route('**/v1/banks?*', (route) =>
      route.fulfill({ json: { items: [{ country: 'DE', name: 'Demo Bank East' }], next_cursor: null } }),
    )
    await page.clock.setFixedTime(new Date(now.getTime() + 11 * 60_000))
    await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
    await expect(bank).toHaveValue('')
    await page.getByRole('button', { name: 'Connect bank' }).click()
    await expect(page.getByText('Choose a bank first.')).toBeVisible()
    await bank.press('ArrowDown')
    await expect(bank).toHaveAttribute('aria-expanded', 'true')
    await expect(page.getByRole('listbox').getByRole('option')).toHaveText('Demo Bank East')
  })

  test('ignores a delayed bank list after switching countries', async ({ page }) => {
    let release!: () => void
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route('**/v1/banks?*country=AT*', async (route) => {
      await held
      await route.continue()
    })
    const pending = page.waitForRequest('**/v1/banks?*country=AT*')
    await page.goto('/en-US/connections?country=AT')
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    await pending
    const country = page.getByLabel('Country', { exact: true })
    await country.selectOption('FR')
    await expect(page.getByText(/This country has no banks/)).toBeVisible()
    release()
    await country.selectOption('DE')
    await page.getByRole('combobox', { name: 'Bank', exact: true }).click()
    await expect(page.getByRole('option', { name: 'Demo Bank' })).toBeVisible()
  })

  test('uses localized coverage without Germany on a phone', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.route('**/v1/bank-countries*', (route) =>
      route.fulfill({ json: { items: ['FR', 'AT'], next_cursor: null } }),
    )
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    await expect(page.getByLabel('Country', { exact: true })).toHaveValue('AT')
    await page.evaluate(() => {
      document.documentElement.style.fontSize = '200%'
    })
    await page.getByRole('combobox', { name: 'Bank', exact: true }).click()
    await expect(page.getByRole('option', { name: 'Alpenbank' })).toBeVisible()
    await expectNoSidewaysScroll(page)
  })

  test.describe('country discovery', () => {
    test.use({ allowStatuses: [401, 502] })
    for (const empty of [true, false]) {
      test('keeps German banks available on ' + (empty ? 'empty coverage' : 'failure'), async ({ page }) => {
        await page.route(
          '**/v1/bank-countries*',
          (route) =>
            route.fulfill(
              empty
                ? { json: { items: [], next_cursor: null } }
                : {
                    status: 502,
                    contentType: 'application/problem+json',
                    json: { title: 'Unavailable', status: 502, code: 'bank_unavailable' },
                  },
            ),
          { times: 1 },
        )
        await page.goto('/en-US/connections?country=AT')
        await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
        const country = page.getByLabel('Country', { exact: true })
        await expect(country).toHaveValue('DE')
        await expect(page.getByRole('combobox', { name: 'Bank', exact: true })).toBeVisible()
        await page.getByRole('button', { name: 'Retry country list' }).click()
        await expect(country).toHaveValue('AT')
      })
    }
  })

  test('keeps the language and consent result on old bank links', async ({ page }) => {
    for (const prefix of ['', '/en-US', '/de-DE']) {
      await page.goto(`${prefix}/bank-access?result=connected&country=DE`)
      await expect(page).toHaveURL(`${prefix || '/en-US'}/connections?result=connected&country=DE`)
    }
  })

  test('sets up the application and connects a bank', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: /Bank account Enable Banking/ }).click()
    await expect(page.getByText('https://api.example.com/v1/bank-callback')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Save application' }).click()
    await expect(page.getByText('Choose the file with the private key.', { exact: true })).toBeVisible()
    await page.getByLabel('Application ID').fill('00000000-aaaa-4bbb-8ccc-111111111111')
    const file = page.getByLabel('Private key file')
    await file.setInputFiles({ name: 'a.pem', mimeType: 'text/plain', buffer: Buffer.from('nothing') })
    await expect(page.getByText('This file holds no private key.')).toBeVisible()
    // Not a key: only the frame that the page looks for.
    const pem = '-----BEGIN PRIVATE KEY-----\nZGVtbw==\n-----END PRIVATE KEY-----\n'
    await file.setInputFiles({ name: 'a.pem', mimeType: 'text/plain', buffer: Buffer.from(pem) })
    await page.getByRole('button', { name: 'Save application' }).click()
    await expect(page.getByRole('heading', { name: 'Add a connection' })).toBeVisible()

    expect((await sent(request)).private_key).toBe(pem)
    const bank = page.getByRole('combobox', { name: 'Bank', exact: true })
    await bank.fill('munchen stdt')
    await expect(page.getByRole('option', { name: 'München Stadtbank' })).toBeVisible()
    await bank.press('ArrowDown')
    await bank.press('Enter')
    await expect(bank).toHaveValue('München Stadtbank')
    const posted = page.waitForRequest(
      (req) => req.method() === 'POST' && req.url().endsWith('/v1/bank-connections'),
    )
    await page.getByRole('button', { name: 'Connect bank' }).click()
    expect((await posted).postDataJSON()).toEqual({
      bank_application_id: expect.any(String),
      bank_country: 'DE',
      bank_name: 'München Stadtbank',
    })
    await expect(page).toHaveURL('/en-US/connections?result=connected')
    await expect(page.getByText('Bank connected')).toBeVisible()
    await page.getByRole('button', { name: 'München Stadtbank' }).click()
    await expect(page.getByRole('button', { name: /Give consent/ })).toBeEnabled()
  })

  test('adds a missing depot from Connections', async ({ page, request }) => {
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: 'Demo Bank' }).click()
    await expect(page.getByRole('button', { name: 'Renew consent Demo Bank' })).toBeEnabled()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    const add = page.getByRole('button', { name: 'Add account' })
    await add.press('Enter')
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Cancel' }).press('Enter')
    await expect(dialog).toBeHidden()
    await expect(add).toBeFocused()

    await add.press('Enter')
    await dialog.getByLabel('Name').fill('Broker')
    await dialog.getByRole('combobox', { name: 'Kind' }).selectOption('depot')
    await dialog.getByLabel('Balance today').fill('5000.25')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Broker' })).toBeVisible()
    await expect(page.getByRole('main')).toContainText('€5,000.25')
    const body = await sent(request)
    expect(body).toMatchObject({ kind: 'depot', balance: '5000.25' })
    expect(body).not.toHaveProperty('iban')
  })

  for (const [locale, text] of [
    [
      'en-US',
      {
        connect: 'Connect Parqet',
        connected: 'Parqet connected',
        another: 'Connect another Parqet account',
        part: 'Account for Securities',
        link: 'Link account Securities',
        done: 'now takes its value from Parqet',
        leftOut: /would then count twice/,
        old: 'Old value',
        limit: /Parqet takes no more requests for now/,
        read: /^Read now/,
        unlink: 'Unlink',
        unlinked: 'Trade Republic Depot is unlinked.',
        ended: /This is the last value from Parqet/,
        positions: 'Positions',
        amount: '€100.00',
        shares: '1.2345678',
        price: '€48.801012',
        remaining: '3 accounts count with an old value from Parqet.',
      },
    ],
    [
      'de-DE',
      {
        connect: 'Parqet verbinden',
        connected: 'Parqet verbunden',
        another: 'Weiteres Parqet-Konto verbinden',
        part: 'Konto für Wertpapiere',
        link: 'Konto verknüpfen Wertpapiere',
        done: 'bekommt seinen Wert jetzt aus Parqet',
        leftOut: /würde dann doppelt zählen/,
        old: 'Alter Wert',
        limit: /Parqet nimmt gerade keine weiteren Anfragen an/,
        read: /^Jetzt lesen/,
        unlink: 'Verknüpfung lösen',
        unlinked: 'Die Verknüpfung von Trade Republic Depot ist gelöst.',
        ended: /Das ist der letzte Wert aus Parqet/,
        positions: 'Positionen',
        amount: '100,00\u00a0€',
        shares: '1,2345678',
        price: '48,801012\u00a0€',
        remaining: '3 Konten zählen mit einem alten Wert aus Parqet.',
      },
    ],
  ] as const) {
    test(`shared renewal shows the portfolios in ${locale}`, async ({ page, request }) => {
      await mock(request, 'empty')
      await page.goto(`/${locale}/connections`)
      await page.getByRole('button', { name: 'Depot Parqet' }).click()
      const clientId = page.getByLabel('Client', { exact: false }).last()
      await expect(page.getByText('https://api.example.com/v1/depot-callback')).toBeVisible()
      await clientId.fill('client-sc')
      await clientId.press('Enter')
      await expect(page.getByText(text.connected, { exact: true })).toBeVisible()
      await page.route('**/v1/depot-connections*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const connection = data.items[0]
        connection.state = 'reconnect'
        connection.links[1].portfolio_id = 'second'
        connection.links[1].portfolio_name = 'Second portfolio'
        await route.fulfill({ response, json: data })
      })
      await page.reload()
      const renew = locale === 'en-US' ? 'Renew access' : 'Zugriff erneuern'
      await page.getByRole('button', { name: renew }).first().click()
      const panel = page.getByRole('dialog')
      await expect(panel).toContainText('Scalable Capital')
      await expect(panel).toContainText('Second portfolio')
      await expect(panel.getByRole('button', { name: renew })).toBeVisible()
    })

    test(`links two depots through Parqet in ${locale}`, async ({ page, request }) => {
      await mock(request, 'depots')
      await page.goto(`/${locale}/connections`)
      await page.getByRole('button', { name: 'Depot Parqet' }).click()
      await expect(page.getByText('https://api.example.com/v1/depot-callback')).toBeVisible()
      const clientId = page.getByLabel('Client', { exact: false }).last()
      await clientId.fill('no client')
      await clientId.press('Enter')
      await expect(clientId).toHaveAttribute('aria-invalid', 'true')
      await expect(clientId).toBeFocused()
      await clientId.fill('client-tr')
      await clientId.press('Enter')
      await expect(page).toHaveURL(`/${locale}/connections?depot=connected`)
      await expect(page.getByText(text.connected, { exact: true })).toBeVisible()

      await page.getByRole('button', { name: 'Trade Republic' }).press('Enter')
      const toggle = page.getByRole('switch', { name: 'Trade Republic Depot' })
      await expect(toggle).toBeChecked()
      await toggle.click()
      await expect(toggle).not.toBeChecked()
      await page.reload()
      await expect(toggle).not.toBeChecked()
      await toggle.click()
      await expect(toggle).toBeChecked()
      await expectAccessible(page)
      await page.keyboard.press('Escape')
      await page.getByRole('button', { name: 'Depot Parqet' }).click()
      await clientId.fill('client-sc')
      await page.getByRole('button', { name: text.connect }).click()
      await expect(page.getByRole('button', { name: 'Scalable Capital' })).toBeVisible()
      await page.goto(`/${locale}/accounts/01970000-0000-7000-8000-000000000111`)
      const main = page.getByRole('main')
      await expect(main).toContainText(text.amount)
      const positions = page.getByRole('region', { name: text.positions })
      await expect(positions).toContainText('US0000000002')
      await expect(positions).toContainText(text.shares)
      await expect(positions).toContainText(text.price)
      await expectAccessible(page)

      await mock(request, 'depot-old')
      await page.goto(`/${locale}/accounts`)
      const row = page.getByRole('listitem').filter({ hasText: 'Trade Republic Depot' })
      await expect(row).toContainText(text.old)
      await expect(row).toContainText(text.amount)
      await page.goto(`/${locale}/net-worth`)
      await expect(page.getByText(text.remaining).first()).toBeVisible()
      await expectAccessible(page)

      await page.goto(`/${locale}/connections`)
      await page.getByRole('button', { name: 'Trade Republic' }).click()
      await expect(page.getByText(text.limit).first()).toBeVisible()
      await expect(page.getByRole('button', { name: text.read })).toBeDisabled()
      await expectAccessible(page)
    })
  }

  test('removes a depot connection and keeps the accounts', async ({ page, request }) => {
    await mock(request, 'depots')
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: 'Depot Parqet' }).click()
    await page.getByLabel('Client ID').fill('client-tr')
    await page.getByRole('button', { name: 'Connect Parqet' }).click()
    await page.getByRole('button', { name: 'Trade Republic' }).click()
    await page.getByRole('button', { name: /^Remove connection Parqet/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove connection' }).click()
    await expect(page.getByRole('button', { name: 'Trade Republic' })).toBeHidden()
    await page.goto('/en-US/accounts')
    await expect(page.getByRole('listitem').filter({ hasText: 'Trade Republic Depot' })).toContainText(
      '€100.00',
    )
  })

  test('says how a refused access to Parqet ended', async ({ page }) => {
    await page.goto('/en-US/connections?depot=refused')
    await expect(page.getByText('No access given')).toBeVisible()
    await page.getByRole('button', { name: 'Hide message' }).click()
    await expect(page).toHaveURL('/en-US/connections')
  })

  test('shows the accesses to Enable Banking once there is one or the bank is chosen', async ({
    page,
    request,
  }) => {
    await mock(request, 'no-application')
    await page.goto('/en-US/connections')
    const heading = page.getByRole('heading', { name: 'Enable Banking accesses' })
    await expect(page.getByRole('heading', { name: 'Add', exact: true })).toBeVisible()
    await expect(heading).toHaveCount(0)
    const tile = page.getByRole('button', { name: /Bank account/ })
    await tile.click()
    await expect(heading).toBeVisible()
    await expect(page.getByRole('heading', { name: 'Enable Banking application' })).toBeVisible()
    await expectAccessible(page)
    await tile.click()
    await expect(heading).toHaveCount(0)
  })

  test.describe('when Parqet does not answer', () => {
    test.use({ allowStatuses: [401, 502, 500] })
    test('keeps the banks and offers a retry', async ({ page }) => {
      let broken = true
      await page.route('**/v1/depot-connections?*', (route) =>
        broken
          ? route.fulfill({
              status: 500,
              contentType: 'application/problem+json',
              json: { title: 'internal', status: 500, code: 'internal' },
              headers: {
                'Access-Control-Allow-Origin': new URL(page.url()).origin,
                'Access-Control-Allow-Credentials': 'true',
              },
            })
          : route.fallback(),
      )
      await page.goto('/en-US/connections')
      await expect(page.getByRole('button', { name: 'Demo Bank' })).toBeVisible()
      const depots = page.getByRole('region', { name: 'Depots through Parqet' })
      const retry = depots.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      broken = false
      await retry.click()
      await expect(retry).toBeHidden()
    })
  })

  test('has no sum for a currency without a known balance', async ({ page }) => {
    await page.route('**/v1/net-worth?*', async (route) => {
      const response = await route.fetch()
      const account = { id: savings, name: 'Dollar depot', kind: 'depot', amount: null, computed: false }
      const missing = [{ currency: 'USD', accounts_missing: 1, accounts: [account] }]
      await route.fulfill({
        response,
        json: { ...(await response.json()), currencies: [], missing_currencies: missing },
      })
    })
    await page.goto('/en-US/net-worth')
    const region = page.getByRole('region', { name: 'USD without a known balance' })
    await expect(region).toContainText('Dollar depot')
    await expect(region).toContainText('No known balance')
    await expect(page.getByRole('main')).not.toContainText('$0')
  })

  test.describe('the limit of syncs', () => {
    test.use({ allowStatuses: [401, 429] })
    test('names when the next one is possible', async ({ page, request }) => {
      await page.clock.install()
      await mock(request, 'limit')
      await page.goto('/en-US/connections')
      await page.getByRole('button', { name: 'Demo Bank' }).click()
      await page.getByRole('button', { name: 'Sync now' }).click()
      const message = page.getByText(/The bank declined the manual sync/)
      await expect(message).toBeVisible()
      await expect(page.getByRole('button', { name: 'Sync now' })).toBeDisabled()
      const text = await message.innerText()
      await page.reload()
      await expect(message).toHaveText(text)
      await page.goto('/de-DE/connections')
      await page.getByRole('button', { name: 'Demo Bank' }).click()
      await expect(page.getByText(/Die Bank hat den manuellen Abruf abgelehnt/)).toBeVisible()
      await page.clock.fastForward('04:00:00')
      await expect(page.getByRole('button', { name: 'Jetzt abrufen' })).toBeEnabled()
    })
  })

  test('shows the pending transactions above the booked ones', async ({ page }) => {
    await page.goto('/en-US/transactions')
    const section = page.getByRole('region', { name: 'Pending' })
    await expect(section.getByRole('listitem')).toHaveCount(2)
    await expect(section).toContainText('They count in no sum.')
    await expect(page.getByRole('heading', { level: 2 })).toHaveText(['Pending', 'Booked'])
    await expectAccessible(page)

    await page.goto(`/en-US/accounts/${joint}`)
    await expect(section.getByRole('listitem')).toHaveText(/Corner Kiosk/)
    await expectAccessible(page)

    await page.goto(`/en-US/accounts/${savings}`)
    await expect(page.getByText('This account has no transactions yet.')).toBeVisible()
    await expect(section).toHaveCount(0)
  })

  test('keeps ended consent on accounts and the overview', async ({ page }) => {
    await page.goto('/en-US')
    const banner = page.getByRole('region', { name: 'Consent of your banks' })
    await expect(page.getByRole('button', { name: 'Renew consent Sample Savings Bank' })).toBeVisible()
    await page.goto('/en-US/transactions')
    await expect(page.getByRole('search')).toBeVisible()
    await expect(banner).toHaveCount(0)
    await page.goto('/en-US/accounts')
    await expect(banner).toContainText('Sample Savings Bank: the consent has ended.')
    await expectAccessible(page)
    await banner.getByRole('link', { name: 'Open Connections' }).click()
    await expect(page.getByRole('button', { name: 'Sample Savings Bank' })).toBeVisible()
    await expect(banner).toHaveCount(0)
  })

  test('names the next run and a consent that ends soon', async ({ page, request }) => {
    await mock(request, 'ending')
    await page.goto('/en-US/connections')
    await page.getByRole('button', { name: 'Demo Bank' }).click()
    const card = page.getByRole('dialog')
    await expect(card.getByRole('term').filter({ hasText: 'Next run' })).toBeVisible()
    await expect(card).toContainText('Renew it now, so that Cashflut keeps reading this bank.')
    await expectAccessible(page)
    await page.goto('/en-US/accounts')
    await expect(page.getByRole('region', { name: 'Consent of your banks' })).toContainText(
      'Demo Bank: the consent ends on',
    )
  })

  test('reads the transactions again after a new account', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await expect(page.getByText('Corner Bakery', { exact: true }).first()).toBeVisible()
    await page.getByRole('link', { name: 'Accounts', exact: true }).click()
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Cash box')
    await dialog.getByLabel('Balance today').fill('50')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Cash box' })).toBeVisible()
    // Without an event of the server, and before the list is old enough to be read again anyway.
    const read = page.waitForRequest((r) => new URL(r.url()).pathname.endsWith('/v1/transactions'), {
      timeout: 3000,
    })
    await page.getByRole('link', { name: 'Transactions', exact: true }).click()
    await read
  })

  test('keeps a manual account with an entry', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/accounts')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(dialog.getByText('Fill in this field.')).toBeVisible()
    await dialog.getByLabel('Name').fill('Cash box')
    await dialog.getByLabel('Currency').fill('xxx')
    await dialog.getByLabel('Balance today').fill('50.25')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(dialog.getByText(/XXX means no currency/)).toBeVisible()
    await dialog.getByLabel('Currency').fill('EUR')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Cash box' })).toBeVisible()
    expect(await sent(request)).toMatchObject({ kind: 'cash', currency: 'EUR', balance: '50.25' })

    await page.getByRole('button', { name: 'Set balance' }).click()
    await dialog.getByLabel('Balance today').fill('1,200')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).amount).toBe('1200')

    await page.getByRole('button', { name: 'Add transaction' }).click()
    await dialog.getByLabel('Amount').fill('3.50')
    await dialog.getByLabel('Name').fill('Ice cream')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add transaction' }).click()
    await expect(dialog).toBeHidden()
    expect((await sent(request)).amount).toBe('-3.50')
    const row = page.getByRole('listitem').filter({ hasText: 'Ice cream' })
    await expect(row).toContainText('Entered by hand')

    await row.getByRole('link', { name: 'Ice cream' }).click()
    const panel = page.getByRole('dialog', { name: 'Ice cream' })
    await panel.getByRole('button', { name: 'Change', exact: true }).click()
    await expect(dialog.getByLabel('Amount')).toHaveValue('3.50')
    await dialog.getByRole('combobox', { name: 'Money' }).selectOption('received')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(panel).toContainText('+€3.50')
    await panel.getByRole('button', { name: 'Close', exact: true }).click()
    await expect(row).toContainText('+€3.50')
    await expectAccessible(page)
    await row.getByRole('link', { name: 'Ice cream' }).click()
    await panel.getByRole('button', { name: 'Delete', exact: true }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click()
    await expect(row).toHaveCount(0)
  })

  test('imports a CSV file with a mapping and a doubtful row, and undoes it', async ({ page, request }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('link', { name: 'Import file' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Import into Holiday savings' })).toBeVisible()
    await page.getByLabel('File from your bank').setInputFiles({
      name: 'turnover.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from('Day;Payee;Amount\n'),
    })
    await expect(page.getByText('Choose the booking date, the date format')).toBeVisible()
    await expect(page.getByText('choose the currency column and update the preview')).toBeVisible()
    await expect(page.getByRole('combobox', { name: 'Currency' })).toBeEnabled()
    await page.getByRole('combobox', { name: 'Date format' }).selectOption('DD.MM.YYYY')
    await page.getByRole('button', { name: 'Update preview' }).click()
    await expect(page.getByRole('button', { name: 'Import 2 transactions' })).toBeVisible()
    await expect(page.getByText('Row 5: unreadable field Amount')).toBeVisible()
    await expect(page.getByText('Corner Bakery')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('checkbox', { name: 'Import row 4' }).click()
    await page.getByRole('button', { name: 'Import 3 transactions' }).click()
    await expect(page).toHaveURL(`/en-US/accounts/${savings}`)
    const fields = await sent(request)
    expect(fields.include).toBe('[4]')
    expect(fields.digest).toBe('digest-1')
    expect(JSON.parse(fields.mapping).date_format).toBe('DD.MM.YYYY')

    await expectAccessible(page)
    await page.getByRole('button', { name: /^Undo import of/ }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Undo import' }).click()
    await expect(page.getByText('No file is imported.')).toBeVisible()
  })

  test('downloads the three exports', async ({ page }) => {
    await page.goto('/en-US/settings#export')
    await expect(page.getByText(/including balances and IBANs/)).toBeVisible()
    await expect(page.getByText(/lists transactions from the accounts you manage/)).toBeVisible()
    await expect(
      page.getByText(/includes your profile, accounts, transactions and conversations/),
    ).toBeVisible()
    for (const [button, name] of [
      ['Download accounts (CSV)', 'accounts.csv'],
      ['Download transactions (CSV)', 'transactions.csv'],
      ['Download all data (JSON)', 'data.json'],
    ] as const) {
      const download = page.waitForEvent('download')
      const request = page.waitForRequest(
        (r) => new URL(r.url()).pathname === '/v1/exports/' + name.split('.')[0],
      )
      await page.getByRole('button', { name: button }).click()
      expect((await download).suggestedFilename()).toBe(name)
      expect(new URL((await request).url()).searchParams.get('reporting')).toBe('EUR')
    }
    await expectAccessible(page)
  })

  test('marks a transaction with a receipt, downloads the year and warns before a deletion', async ({
    page,
  }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Add transaction' }).click()
    const entry = page.getByRole('dialog')
    await entry.getByLabel('Amount').fill('49.90')
    await entry.getByLabel('Name').fill('Desk Shop')
    await entry.getByRole('button', { name: 'Add transaction' }).click()
    await expect(entry).toBeHidden()

    await page.getByRole('button', { name: /^Mark for taxes Desk Shop/ }).click()
    const dialog = page.getByRole('dialog', { name: 'Mark for taxes' })
    await dialog.getByRole('button', { name: 'Mark for taxes' }).click()
    await expect(dialog.getByLabel('Kind')).toBeFocused()
    await dialog.getByLabel('Kind').selectOption('work')
    await dialog.getByLabel('Note').fill('Desk')
    await dialog.getByRole('button', { name: 'Mark for taxes' }).click()
    const marked = page.getByRole('dialog', { name: 'Tax mark' })
    await marked.getByLabel('Add a receipt').setInputFiles({
      name: 'receipt.pdf',
      mimeType: 'application/pdf',
      buffer: Buffer.from('%PDF-1.7'),
    })
    await expect(marked.getByRole('list', { name: 'Receipts' })).toContainText('receipt.pdf')
    await expectAccessible(page)
    const stored = page.waitForEvent('download')
    await marked.getByRole('button', { name: 'Download the receipt receipt.pdf' }).click()
    expect((await stored).suggestedFilename()).toBe('receipt.pdf')
    await marked.getByRole('button', { name: 'Remove mark' }).click()
    await expect(page.getByRole('alertdialog')).toContainText('1 receipt are deleted')
    await page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' }).click()
    await marked.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByRole('button', { name: /^Tax mark Desk Shop/ })).toBeVisible()

    await page.getByRole('button', { name: 'Delete account' }).click()
    const confirm = page.getByRole('alertdialog')
    await expect(confirm).toContainText('Also deleted: 1 tax mark and 1 receipt.')
    await expectAccessible(page)
    await confirm.getByRole('button', { name: 'Cancel' }).click()

    await page.getByRole('link', { name: 'Taxes', exact: true }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Taxes' })).toBeVisible()
    await expect(page.getByRole('listitem').filter({ hasText: 'Desk Shop' })).toContainText('Work')
    await expectAccessible(page)
    const year = new Date().getFullYear()
    const archive = page.waitForEvent('download')
    await page.getByRole('button', { name: `Download ${year} (ZIP)` }).click()
    expect((await archive).suggestedFilename()).toBe(`taxes-${year}.zip`)
  })

  test('shows the stored values when a changed mark is opened again', async ({ page }) => {
    await page.goto('/en-US/transactions')
    await page.locator('[data-booking]').filter({ hasText: 'Corner Bakery' }).first().click()
    await page
      .getByRole('button', { name: /^Mark for taxes/ })
      .first()
      .click()
    const added = page.getByRole('dialog', { name: 'Mark for taxes' })
    await added.getByLabel('Kind').selectOption('work')
    await added.getByLabel('Note').fill('first')
    await added.getByRole('button', { name: 'Mark for taxes' }).click()
    const dialog = page.getByRole('dialog', { name: 'Tax mark' })
    await dialog.getByRole('button', { name: 'Cancel' }).click()

    const reopen = page.getByRole('button', { name: /^Tax mark/ })
    await reopen.click()
    await expect(dialog.getByLabel('Note')).toHaveValue('first')
    await dialog.getByLabel('Kind').selectOption('health')
    await dialog.getByLabel('Year').fill('2020')
    await dialog.getByLabel('Note').fill('second')
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()

    await reopen.click()
    await expect(dialog.getByRole('button', { name: 'Save' })).toBeEnabled()
    await expect(dialog.getByLabel('Note')).toHaveValue('second')
    await expect(dialog.getByLabel('Kind')).toHaveValue('health')
    await expect(dialog.getByLabel('Year')).toHaveValue('2020')
  })

  test('counts the marks of each deletion for its own target', async ({ page, request }) => {
    await mock(request, 'tax-marks')
    const confirm = page.getByRole('alertdialog')
    const counted = async (open: () => Promise<void>, query: RegExp, text: string) => {
      const asked = page.waitForRequest(/\/v1\/tax-mark-counts/)
      await open()
      expect(new URL((await asked).url()).search).toMatch(query)
      await expect(confirm).toContainText(text)
      await confirm.getByRole('button', { name: 'Cancel' }).click()
      await expect(confirm).toBeHidden()
    }

    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('link', { name: 'Desk Shop' }).click()
    await counted(
      () => page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click(),
      /^\?transaction_id=[\w-]+$/,
      'Also deleted: 1 tax mark and 1 receipt.',
    )
    await page.goto(`/en-US/accounts/${savings}`)
    await counted(
      () => page.getByRole('button', { name: /^Undo import of/ }).click(),
      /^\?import_id=[\w-]+$/,
      'Also deleted: 1 tax mark.',
    )
    await page.goto('/en-US/account?panel=delete')
    await page.getByRole('button', { name: 'Delete account' }).click()
    await expect(page.getByRole('dialog').last()).toContainText('Also deleted: 3 tax marks and 1 receipt.')
  })

  test.describe('when the marks cannot be counted', () => {
    test.use({ allowStatuses: [401, 500] })

    test('keeps the deletion off', async ({ page }) => {
      await page.route(/\/v1\/tax-mark-counts/, (route) =>
        route.fulfill({
          status: 500,
          contentType: 'application/problem+json',
          headers: {
            'Access-Control-Allow-Origin': new URL(page.url()).origin,
            'Access-Control-Allow-Credentials': 'true',
          },
          body: JSON.stringify({ type: 'about:blank', title: 'Failed', status: 500, code: 'internal' }),
        }),
      )
      await page.goto('/en-US/account?panel=delete')
      await expect(page.getByText('Cashflut could not count the tax marks', { exact: false })).toBeVisible()
      await expect(page.getByRole('button', { name: 'Delete account' })).toHaveCount(0)
    })
  })

  test('marks without a file store and offers no receipts', async ({ page, request }) => {
    await mock(request, 'no-files')
    await page.goto('/en-US/transactions')
    await page.locator('[data-booking]').filter({ hasText: 'Corner Bakery' }).first().click()
    await page
      .getByRole('button', { name: /^Mark for taxes/ })
      .first()
      .click()
    const dialog = page.getByRole('dialog', { name: 'Mark for taxes' })
    await dialog.getByLabel('Kind').selectOption('donations')
    await expect(dialog.getByLabel('Add a receipt')).toHaveCount(0)
    await dialog.getByRole('button', { name: 'Mark for taxes' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('button', { name: /^Tax mark/ })).toHaveCount(1)
  })

  test('deletes the own account after a confirmation', async ({ page }) => {
    await page.goto('/de-DE/account?panel=delete')
    await expect(page).toHaveTitle('Dein Konto - Cashflut')
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Konto löschen' }).click()
    const proof = page.getByRole('dialog').last()
    await expect(proof).toContainText('Du bekommst keine E-Mail zur Bestätigung')
    await proof.getByRole('button', { name: 'Example ID' }).click()
    await expect(page).toHaveURL('/account/return')
    await page.getByRole('dialog').getByRole('button', { name: 'Konto löschen' }).click()
    await expect(page).toHaveURL('/de-DE/sign-in')
    await expect(page.getByText('Dein Konto ist geschlossen.')).toBeVisible()
  })

  for (const view of ['person', 'household'] as const) {
    test('reconciles recipient payments in ' + view, async ({ page }) => {
      const today = new Date()
      const month = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth() - 1, 1))
        .toISOString()
        .slice(0, 7)
      await page.goto('/en-US/statistics?view=' + view + '&month=' + month)
      const group = page.getByRole('link', { name: /Green Grocer.*payments/ })
      const summary = await group.innerText()
      await group.click()
      await expect(page).toHaveURL(new RegExp('view=' + view + '&from=' + month + '&to=' + month))
      const rows = page.locator('main a[href*="/transactions/"]').filter({ hasText: 'Green Grocer' })
      await expect(rows.first()).toBeVisible()
      const count = await rows.count()
      expect(count).toBeGreaterThan(1)
      const cents = view === 'person' ? 3108 : 6215
      const total = cents * count
      const amount = '€' + Math.floor(total / 100) + '.' + String(total % 100).padStart(2, '0')
      expect(summary).toContain(count + ' payments')
      expect(summary).toContain(amount)
      await expect(page.getByText(new RegExp(count + ' payments .*' + amount + ' total'))).toBeVisible()
      const date = new Date(month + '-01T00:00:00Z')
      const shortMonth = date.toLocaleString('en-US', { month: 'short', timeZone: 'UTC' })
      for (const row of await rows.all()) {
        await expect(row).toContainText(view === 'person' ? '€31.08' : '€62.15')
        await expect(row).toContainText(new RegExp(shortMonth + ' [0-9]+, ' + date.getUTCFullYear()))
      }
    })
  }

  for (const [period, actions] of [
    ['a calendar month', []],
    ['a salary period', ['salary', 'by-salary']],
  ] as const) {
    test('opens the recipients of ' + period + ' in the months it covers', async ({ page, request }) => {
      for (const action of actions) await mock(request, action)
      const monthsAgo = (n: number) => {
        const now = new Date()
        return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - n, 1)).toISOString().slice(0, 7)
      }
      // The salary period with the name of last month starts on the 28th of the month before.
      const from = monthsAgo(actions.length ? 2 : 1)
      const to = monthsAgo(1)
      await page.route('**/v1/statistics?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const [first] = data.currencies[0].recipients
        data.currencies[0].recipients.push({ ...first, name: 'Example Employer', side: 'income' })
        await route.fulfill({ response, json: data })
      })
      await page.goto('/en-US/statistics?month=' + to)
      const spending = page.getByRole('link', { name: /Green Grocer.*payments/ })
      const count = Number(/(\d+) payments/.exec(await spending.innerText())![1])
      await page.getByText('More', { exact: true }).click()
      const months = new RegExp('/recipients/.*from=' + from + '&to=' + to)
      await expect(page.getByRole('link', { name: /Example Employer.*payments/ })).toHaveAttribute(
        'href',
        months,
      )
      await spending.click()
      await expect(page).toHaveURL(months)
      await expect(page.getByLabel('From', { exact: true })).toHaveValue(from)
      await expect(page.getByLabel('To', { exact: true })).toHaveValue(to)
      const rows = page.locator('main a[href*="/transactions/"]').filter({ hasText: 'Green Grocer' })
      await expect(rows.first()).toBeVisible()
      // The months of a salary period hold each of its payments, and can hold others.
      if (actions.length) expect(await rows.count()).toBeGreaterThanOrEqual(count)
      else expect(await rows.count()).toBe(count)
    })
  }

  for (const width of [360, 1440]) {
    test('labels the descending balance after a gap at ' + width, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 })
      await page.route('**/v1/statistics?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        data.currencies[0].balances = [
          { month: '2026-01', amount: '800', computed: false, accounts_missing: 1 },
          { month: '2026-03', amount: '700', computed: false, accounts_missing: 0 },
          { month: '2026-04', amount: '100', computed: false, accounts_missing: 0 },
        ]
        await route.fulfill({ response, json: data })
      })
      await page.goto('/en-US/statistics?month=2026-04')
      const chart = page.getByRole('img', { name: /Line chart of the balances/ })
      const endpoint = chart.locator('svg text').filter({ hasText: '€100.00' })
      await expect(endpoint).toBeVisible()
      const bounds = (await chart.boundingBox())!
      const label = (await endpoint.boundingBox())!
      expect(label.y).toBeGreaterThan(bounds.y + bounds.height / 2)
      expect(label.x + label.width).toBeLessThanOrEqual(bounds.x + bounds.width)
      for (const text of ['Missing balances', 'Subcategories of Living']) {
        const toggle = page.locator('summary').filter({ hasText: text })
        await expect(toggle).toHaveText(text)
        expect((await toggle.boundingBox())!.height).toBeGreaterThanOrEqual(width === 360 ? 44 : 24)
        await toggle.press('Enter')
      }
      await expect(page.getByText(/Some points leave out accounts/)).toBeVisible()
    })
  }

  test('reconciles German category links across months and scopes', async ({ page, request }) => {
    await mock(request, 'report-demo')
    const now = new Date()
    for (const [view, back] of [
      ['person', 0],
      ['person', 1],
      ['household', 1],
      ['household', 0],
    ] as const) {
      const month = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 1))
        .toISOString()
        .slice(0, 7)
      for (const [name, category, base] of [
        ['Wohnen', 10, 98000],
        ['Lebensmittel', 13, 41230],
      ] as const) {
        await page.goto('/de-DE/statistics?view=' + view + '&month=' + month)
        const region = page.getByRole('region', { name: 'Ausgaben nach Kategorie' })
        const link = region.getByRole('listitem').filter({ hasText: name }).getByRole('link').first()
        const text = await link.innerText()
        const pending = page.waitForResponse((r) => r.url().includes('/v1/statistics/transactions?'))
        await link.click()
        const { items } = await (await pending).json()
        expect(items).toHaveLength(view === 'person' ? 2 : 1)
        let total = 0n
        for (const { transaction, counted_amount } of items) {
          expect(transaction.booking_date.slice(0, 7)).toBe(month)
          expect(transaction.category_id).toBe(categoryId(transaction.space_id, category))
          if (view === 'household') expect(transaction.space_id).toBe(householdSpace.id)
          total -= BigInt(counted_amount.replace('.', ''))
        }
        expect(total).toBe(BigInt(text.replace(/\D/g, '')))
        if (view === 'person' && !back) expect(total).toBe(BigInt(base))
      }
    }

    await page.goto('/en-US/budgets')
    const housing = page.getByRole('region', { name: 'This year' }).getByRole('link', { name: /Wohnen/ })
    const amount = await housing.innerText()
    const pending = page.waitForResponse((r) => r.url().includes('/v1/statistics/transactions?'))
    await housing.click()
    const { items } = await (await pending).json()
    expect(items).toHaveLength(2 * (now.getUTCMonth() + 1))
    let spent = 0n
    for (const { counted_amount } of items) spent -= BigInt(counted_amount.replace('.', ''))
    expect(spent).toBe(BigInt(amount.replace(/\D/g, '')))
  })

  test('expands spending categories and retains the saved account order in the German reports', async ({
    page,
    request,
  }) => {
    await mock(request, 'report-demo')
    await page.goto('/de-DE/statistics')
    const categories = page.getByRole('region', { name: 'Ausgaben nach Kategorie' })
    await expect(categories.getByRole('listitem')).toHaveCount(5)
    await expect(categories).toContainText(/12\s*% mehr/)
    await expect(categories).toContainText(/31\s*% weniger/)
    const comparison = categories.getByRole('link').filter({ hasText: /12\s*% mehr/ })
    await expect(comparison).toHaveAttribute('title', /368,00/)
    await categories.getByRole('button', { name: 'Als Tabelle zeigen' }).click()
    await expect(
      categories.getByRole('table').getByRole('link', { name: /Lebensmittel.*368,00/ }),
    ).toBeVisible()
    await categories.getByRole('button', { name: 'Diagramm anzeigen' }).click()
    await categories.getByRole('button', { name: '2 weitere anzeigen' }).press('Enter')
    await expect(categories.getByRole('listitem')).toHaveCount(7)
    await categories.getByRole('button', { name: 'Weniger anzeigen' }).press('Enter')
    await expect(categories.getByRole('listitem')).toHaveCount(5)
    await page.goto('/de-DE/net-worth')
    const links = page.getByRole('main').getByRole('listitem').getByRole('link')
    await expect(links).toHaveText([
      'Depot Altersvorsorge',
      'Tagesgeld',
      'Urlaub',
      'Depot Spielgeld',
      'Girokonto',
      'Haushaltskonto',
      'Rücklage',
      'Autokredit',
    ])
  })

  test('shows the statistics of a person and of the household', async ({ page }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Statistics' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Statistics' })).toBeVisible()
    await expect(page.getByText('This month is not over yet.')).toBeVisible()
    const income = page.getByRole('link', { name: /^Income, / }).first()
    const own = await income.textContent()
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(page).toHaveURL(/view=household/)
    await expect(income).not.toHaveText(own!)
    await expect(page.getByRole('img', { name: /Bar chart of income and spending/ })).toBeVisible()
    await expect(page.getByRole('img', { name: /Line chart of the balances/ })).toBeVisible()
    // The right end of a chart is the running month. Its tooltip works under the policy of the app.
    const running = new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric' }).format(new Date())
    for (const [name, amounts] of [
      [/Bar chart/, ['Income', '€1,710.00', 'Spending', '€1,140.00']],
      [/Line chart/, ['Balance', '€5,352.00']],
    ] as const) {
      const chart = page.getByRole('img', { name })
      await chart.scrollIntoViewIfNeeded()
      await expect(chart).not.toContainText(running)
      const box = (await chart.boundingBox())!
      // The chart answers a moving pointer, and only once it has wired its events: move until it does.
      const label = chart.locator('svg text').filter({ hasText: amounts[1] })
      const end = name.test('Line chart') ? (await label.boundingBox())!.x - box.x : box.width - 10
      let x = end - 16
      await expect(async () => {
        x = x === end - 12 ? end - 16 : end - 12
        await chart.hover({ position: { x, y: box.height / 2 } })
        await expect(chart).toContainText(running, { timeout: 500 })
      }).toPass()
      for (const text of amounts) await expect(chart).toContainText(text)
    }
    await expectAccessible(page)
  })

  test('keeps the month and the comparison after a reload', async ({ page }) => {
    await page.goto('/en-US/statistics')
    const next = page.getByRole('button', { name: 'Next month' })
    await expect(next).toBeDisabled()
    await page.getByRole('button', { name: 'Previous month' }).click()
    await expect(page.getByText('This month is not over yet.')).toBeHidden()
    await page.getByLabel('Compare with').selectOption('average')
    await expect(page).toHaveURL(/month=\d{4}-\d{2}.*compare=average/)
    await expect(page.getByText('Average over 12 months')).toBeVisible()
    const address = page.url()
    await page.reload()
    await expect(page.getByLabel('Compare with')).toHaveValue('average')
    await expect(next).toBeEnabled()
    expect(page.url()).toBe(address)
  })

  test('opens the list behind a figure and keeps the choice on the way back', async ({ page }) => {
    await page.goto('/en-US/statistics?view=household&compare=last_year')
    await page
      .getByRole('link', { name: /^Living, / })
      .first()
      .click()
    await expect(page.getByRole('heading', { level: 1, name: /^Spending, / })).toBeVisible()
    await expect(page).toHaveURL(/statistics\/transactions\?.*currency=EUR.*figure=spending.*category_id=/)
    expect(new URL(page.url()).searchParams.get('reporting')).toBe('EUR')
    await expect(page.getByRole('main').getByRole('listitem')).toHaveCount(5)
    await expectAccessible(page)
    await page.getByRole('link', { name: 'Back to statistics' }).click()
    await expect(page.getByRole('button', { name: 'Household', exact: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(page.getByLabel('Compare with')).toHaveValue('last_year')
  })

  test('shows what counts beside what was booked', async ({ page }) => {
    await page.goto('/en-US/statistics/transactions?currency=EUR&figure=spending')
    const rows = page.getByRole('main').getByRole('listitem')
    await expect(rows).toHaveCount(5)
    // The transactions of the joint account count half for a person.
    await expect(rows.getByText(/^Booked: /)).toHaveCount(2)
  })

  test('has the data of a chart in a table below it', async ({ page }) => {
    await page.goto('/en-US/statistics')
    const months = page.getByRole('region', { name: 'Income and spending per month' })
    await months.getByTitle('Show as table').click()
    await expect(months.getByRole('row')).toHaveCount(14)
    await months
      .getByRole('link', { name: /^Spending, / })
      .first()
      .click()
    await expect(page.getByRole('heading', { level: 1, name: /^Spending, / })).toBeVisible()
  })

  test('leads from empty statistics to the bank access', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/statistics')
    await expect(page.getByText('No figures for this period')).toBeVisible()
    await page.getByRole('main').getByRole('link', { name: 'Connect a bank' }).click()
    await expect(page).toHaveURL('/en-US/connections')
  })

  test.describe('when the statistics do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/statistics')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Spending by category' })).toBeVisible()
    })
  })

  test('shows the net worth of a person and of the household', async ({ page }) => {
    await page.goto('/en-US')
    await page.getByRole('link', { name: 'Net worth' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Net worth' })).toBeVisible()
    const figures = page.getByRole('main').locator('dl').first().getByRole('definition')
    await expect(figures).toHaveCount(2)
    const own = await figures.first().textContent()
    const rows = page.getByRole('region', { name: 'Accounts in this month' }).getByRole('listitem')
    await expect(rows.filter({ hasText: 'Joint account' })).toContainText('€1,728.39')
    await expect(page.getByRole('img', { name: /Line chart of the net worth/ })).toBeVisible()
    const course = page.getByRole('region', { name: 'Course' })
    await course.getByTitle('Show as table').click()
    await expect(course.getByRole('row')).toHaveCount(14)
    await expect(course.getByRole('link').first()).toHaveAttribute('href', /net-worth.*view=person/)
    await expectAccessible(page)

    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(page).toHaveURL(/view=household/)
    await expect(page).not.toHaveURL(/compare=/)
    await expect(figures.first()).not.toHaveText(own!)
    await expect(rows.filter({ hasText: 'Joint account' })).toContainText('€3,456.78')
    await expect(rows.filter({ hasText: 'Everyday account' })).toHaveCount(0)

    await page.getByRole('button', { name: 'Previous month' }).click()
    await expect(page.getByRole('button', { name: 'Next month' })).toBeEnabled()
    const address = page.url()
    await page.reload()
    expect(page.url()).toBe(address)
    await expect(page.getByRole('button', { name: 'Household', exact: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    await expect(page.getByRole('button', { name: 'Next month' })).toBeEnabled()

    await rows.getByRole('link', { name: 'Joint account' }).click()
    await expect(page).toHaveURL(`/en-US/accounts/${joint}`)
  })

  test('adds a depot without an IBAN and counts it', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/accounts')
    await page.getByRole('button', { name: 'Add account' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Broker')
    await dialog.getByRole('combobox', { name: 'Kind' }).selectOption('depot')
    await expect(dialog.getByLabel('IBAN')).toHaveCount(0)
    await dialog.getByLabel('Balance today').fill('5000')
    await dialog.getByRole('button', { name: 'Add account' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Broker' })).toBeVisible()
    expect(await sent(request)).toMatchObject({ kind: 'depot', balance: '5000' })
    expect(await sent(request)).not.toHaveProperty('iban')

    await page.getByRole('link', { name: 'Net worth' }).click()
    const row = page.getByRole('region', { name: 'Accounts in this month' }).getByRole('listitem')
    await expect(row).toContainText('Demo Bank')
    await expect(row).not.toContainText('Depot')
    await expect(row).toContainText('€5,000.00')
  })

  test('leads from an empty net worth to the accounts', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/net-worth')
    await expect(page.getByText('No net worth for these months')).toBeVisible()
    await page.getByRole('main').getByRole('link', { name: 'Open accounts' }).click()
    await expect(page).toHaveURL('/en-US/accounts')
  })

  const largest = '1234591662.94'
  // The data of the mock is short, so the answers get a long name and an amount over a billion.
  type Currency = { months: object[]; recipients: object[] }
  const largeAmounts: Record<string, { widths: number[]; change: (currency: Currency) => void }> = {
    statistics: {
      widths: [390, 1280, 1920],
      change(currency) {
        const name = 'Stadtwerke Beispielhausen Versorgungs- und Verkehrsgesellschaft'
        const [recipient] = currency.recipients
        currency.recipients = ['', ' Nord', ' West'].map((part, n) => ({
          ...recipient,
          transaction_id: sampleId(900 + n),
          name: name + part,
          total: `-${largest}`,
        }))
      },
    },
    'net-worth': {
      widths: [360, 390],
      // The last month is the figure above the chart.
      change(currency) {
        Object.assign(currency.months.at(-1)!, { amount: largest, assets: largest, debts: '0.00' })
      },
    },
    forecast: {
      widths: [360, 390],
      change(currency) {
        const range = { low: '1233591662.94', high: '1235591662.94' }
        Object.assign(currency.months.at(-1)!, { amount: largest, ...range })
      },
    },
  }
  for (const locale of ['en-US', 'de-DE'] as const) {
    for (const [path, { widths, change }] of Object.entries(largeAmounts)) {
      test(`keeps each large number on one line on ${path} in ${locale}`, async ({ page }) => {
        await page.route(`**/v1/${path}?*`, async (route) => {
          const response = await route.fetch()
          const data = await response.json()
          change(data.currencies[0])
          await route.fulfill({ response, json: data })
        })
        const shown = locale === 'de-DE' ? /1\.234\.591\.662,94/ : /1,234,591,662\.94/
        await page.goto(`/${locale}/${path}`)
        for (const width of widths) {
          await test.step(`at ${width} pixels`, async () => {
            await page.setViewportSize({ width, height: 900 })
            await expect(page.getByRole('main').getByText(shown).first()).toBeVisible()
            await expectWholeNumbers(page)
            await expectNoSidewaysScroll(page)
          })
        }
      })
    }
  }

  test('shows a figure of zero as large as the others', async ({ page }) => {
    await page.route('**/v1/statistics?*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.currencies[0].months.at(-1).saved = '0.00'
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/statistics')
    const main = page.getByRole('main')
    const size = (text: Locator) => text.evaluate((element) => getComputedStyle(element).fontSize)
    const income = main.getByRole('definition').getByRole('link', { name: /^Income/ })
    expect(await size(main.getByText('€0.00', { exact: true }))).toBe(await size(income))
  })

  test('keeps the table button of the categories in the corner', async ({ page }) => {
    // The German texts need the most room.
    await page.goto('/de-DE/statistics')
    const card = page.getByRole('region', { name: 'Ausgaben nach Kategorie' })
    for (const width of [360, 1280, 1366, 1920]) {
      await page.setViewportSize({ width, height: 900 })
      const title = (await card.getByRole('heading', { level: 2 }).boundingBox())!
      const button = (await card.getByRole('button', { name: 'Als Tabelle zeigen' }).boundingBox())!
      const box = (await card.boundingBox())!
      expect(button.y).toBeLessThan(title.y + title.height)
      expect(button.y + button.height).toBeGreaterThan(title.y)
      // The border and the padding of the card are left.
      expect(box.x + box.width - (button.x + button.width)).toBe(17)
    }
  })

  test.describe('when the net worth does not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/net-worth')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Accounts in this month' })).toBeVisible()
    })
  })

  test('confirms, rejects and brings back a suggestion', async ({ page, request }) => {
    await page.goto('/en-US/contracts')
    await page.getByRole('link', { name: /suggestions$/ }).press('Enter')
    await expect(page.locator('#suggestions')).toBeFocused()
    const suggestions = page.getByRole('region', { name: 'Suggestions', exact: true })
    await expect(suggestions.getByRole('listitem').filter({ hasText: 'Bike Insurance' })).toContainText(
      'Rests on 2 payments only',
    )
    await expectAccessible(page)

    await page.getByRole('button', { name: 'Confirm Streaming Box' }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByLabel('Amount of one payment')).toHaveValue('9.99')
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add contract' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '9.99', counterparty_name: 'Streaming Box' })
    await expect(page.getByRole('region', { name: 'Running contracts' })).toContainText('Streaming Box')

    await page.getByRole('button', { name: 'Dismiss Bike Insurance' }).click()
    const ask = page.getByRole('alertdialog')
    await expect(ask).toContainText('does not suggest it again')
    await ask.getByRole('button', { name: 'Reject' }).click()
    await expect(suggestions).toHaveCount(0)
    await page.reload()
    await page.locator('summary').filter({ hasText: 'Rejected suggestions' }).click()
    await expect(page.getByRole('region', { name: 'Rejected suggestions' })).toContainText('Bike Insurance')
    await page.getByRole('button', { name: 'Bring back Bike Insurance' }).click()
    await expect(suggestions).toContainText('Bike Insurance')
  })

  test('submits the selected currency of a mixed contract account', async ({ page, request }) => {
    await mock(request, 'mixed')
    await page.goto('/de-DE/contracts')
    await page.getByRole('button', { name: 'Hinzufügen', exact: true }).press('Enter')
    await page.getByRole('menuitem', { name: 'Vertrag anlegen' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name', { exact: true }).fill('Zeitung')
    await dialog.getByLabel('Bezahlt von').selectOption({ label: 'Joint account' })
    await dialog.getByLabel('Währung').selectOption('USD')
    await dialog.getByLabel('Betrag einer Zahlung').fill('24,50')
    await dialog.getByLabel('Nächste Fälligkeit').fill('2027-01-15')
    await dialog.getByRole('button', { name: 'Vertrag anlegen' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '24.50', currency: 'USD' })
  })

  test('adds, changes and deletes a contract by hand', async ({ page, request }) => {
    await page.goto('/de-DE/contracts')
    await page.getByRole('button', { name: 'Hinzufügen', exact: true }).press('Enter')
    await page.getByRole('menuitem', { name: 'Vertrag anlegen' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Vertrag anlegen' }).click()
    await expect(dialog.getByText('Wähle ein Konto.')).toBeVisible()
    await expectAccessible(page)
    await dialog.getByLabel('Name', { exact: true }).fill('Zeitung')
    await dialog.getByLabel('Bezahlt von').selectOption({ label: 'Everyday account' })
    await dialog.getByLabel('Betrag einer Zahlung').fill('24,50')
    await dialog.getByLabel('Abstand', { exact: true }).selectOption('custom')
    await dialog.getByLabel('Wiederholen alle').fill('2')
    await dialog.getByLabel('Einheit', { exact: true }).selectOption('week')
    await dialog.getByLabel('Nächste Fälligkeit').fill('2027-01-15')
    await dialog.getByLabel('Verlängert sich nach dem Enddatum von selbst').check()
    await dialog.getByLabel('Enddatum', { exact: true }).fill('2027-12-31')
    await dialog.getByRole('button', { name: 'Vertrag anlegen' }).click()
    await expect(dialog).toHaveCount(0)
    expect(await sent(request)).toMatchObject({
      amount: '24.50',
      currency: 'EUR',
      renewal_months: 12,
      interval: 'custom',
      interval_count: 2,
      interval_unit: 'week',
    })
    await expect(page.getByText('Alle 2 Wochen', { exact: false })).toBeVisible()

    await page.getByRole('button', { name: 'Zeitung', exact: true }).click()
    await page.getByRole('button', { name: 'Bearbeiten Zeitung' }).click()
    await expect(dialog.getByLabel('Wiederholen alle')).toHaveValue('2')
    await dialog.getByLabel('Name', { exact: true }).fill('Wochenzeitung')
    await dialog.getByRole('button', { name: 'Speichern' }).click()
    await expect(dialog).toHaveCount(0)
    await page.getByRole('button', { name: 'Wochenzeitung', exact: true }).click()
    await page.getByRole('button', { name: 'Löschen Wochenzeitung' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Löschen' }).click()
    await expect(page.getByRole('heading', { name: 'Wochenzeitung' })).toHaveCount(0)
  })

  test('keeps the documents of a contract', async ({ page }) => {
    await page.goto('/en-US/contracts')
    await page.getByRole('button', { name: 'Phone plan', exact: true }).click()
    await page.getByRole('button', { name: 'Documents Phone plan' }).click()
    const dialog = page.getByRole('dialog', { name: 'Phone plan' })
    await expect(dialog).toContainText('Only you see these documents.')
    const list = dialog.getByRole('list', { name: 'Documents' })
    await expect(list).toContainText('contract.pdf')
    await dialog.getByLabel('Add a document').setInputFiles({
      name: 'letter.pdf',
      mimeType: 'application/pdf',
      buffer: Buffer.from('%PDF-1.7'),
    })
    await expect(list).toContainText('letter.pdf')
    await expectAccessible(page)
    const stored = page.waitForEvent('download')
    await dialog.getByRole('button', { name: 'Download the document letter.pdf' }).click()
    expect((await stored).suggestedFilename()).toBe('letter.pdf')
    await dialog.getByRole('button', { name: 'Delete the document letter.pdf' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete document' }).click()
    await expect(list).not.toContainText('letter.pdf')
    await dialog.getByRole('button', { name: 'Close' }).click()
    await expect(dialog).toHaveCount(0)

    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await page.getByRole('button', { name: 'Home internet' }).click()
    await page.getByRole('button', { name: 'Documents Home internet' }).click()
    const shared = page.getByRole('dialog', { name: 'Home internet' })
    await expect(shared).toContainText('All members of Home see these documents and can delete them.')
    await expect(shared).toContainText('No document yet.')
  })

  test('names the documents before each deletion', async ({ page, request }) => {
    await mock(request, 'savings-contract')
    const confirm = page.getByRole('alertdialog')
    const counted = async (open: () => Promise<void>) => {
      await open()
      await expect(confirm).toContainText('Also deleted: 1 contract document.')
      await confirm.getByRole('button', { name: 'Cancel' }).click()
      await expect(confirm).toBeHidden()
    }
    await page.goto('/en-US/contracts')
    await page.getByRole('button', { name: 'Phone plan' }).click()
    await counted(() => page.getByRole('button', { name: 'Delete Phone plan' }).click())
    await page.goto(`/en-US/accounts/${savings}`)
    await counted(() => page.getByRole('button', { name: 'Delete account' }).click())
    await page.goto('/en-US/account?panel=delete')
    await page.getByRole('button', { name: 'Delete account' }).click()
    await expect(page.getByRole('dialog').last()).toContainText('Also deleted: 1 contract document.')
  })

  test.describe('when the documents cannot be counted', () => {
    test.use({ allowStatuses: [401, 500] })

    test('keeps the deletion of a contract off', async ({ page }) => {
      await page.route(/\/v1\/contract-document-counts/, (route) =>
        route.fulfill({
          status: 500,
          contentType: 'application/problem+json',
          headers: {
            'Access-Control-Allow-Origin': new URL(page.url()).origin,
            'Access-Control-Allow-Credentials': 'true',
          },
          body: JSON.stringify({ type: 'about:blank', title: 'Failed', status: 500, code: 'internal' }),
        }),
      )
      await page.goto('/en-US/contracts')
      await page.getByRole('button', { name: 'Phone plan', exact: true }).click()
      await page.getByRole('button', { name: 'Delete Phone plan' }).click()
      const confirm = page.getByRole('alertdialog')
      await expect(confirm).toContainText('Cashflut could not count the contract documents')
      await expect(confirm.getByRole('button', { name: 'Delete' })).toBeDisabled()
    })
  })

  test('offers no documents without a file store', async ({ page, request }) => {
    await mock(request, 'no-files')
    const asked = page.waitForResponse(/\/v1\/file-storage/)
    await page.goto('/en-US/contracts')
    await asked
    await page.getByRole('button', { name: 'Phone plan' }).click()
    await expect(page.getByRole('button', { name: 'Delete Phone plan' })).toBeVisible()
    await expect(page.getByRole('button', { name: /^Documents/ })).toHaveCount(0)
  })

  test('sums the own part and the household apart', async ({ page }) => {
    await page.goto('/en-US/contracts')
    await expect(page.getByRole('button', { name: 'Phone plan' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Home internet' })).toHaveCount(0)
    await page.locator('summary').filter({ hasText: 'Ended contracts' }).click()
    await expect(page.getByRole('region', { name: 'Ended contracts' })).toContainText('Old gym')
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(page).toHaveURL('/en-US/contracts?view=household')
    await page.reload()
    await expect(page.getByRole('region', { name: 'Running contracts' })).toContainText('Home internet')
    await expect(page.getByText('Phone plan')).toHaveCount(0)
  })

  test('offers to add a contract when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/contracts')
    await expect(page.getByText('No contracts yet')).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Add', exact: true }).press('Enter')
    await page.getByRole('menuitem', { name: 'Add contract' }).click()
    await expect(page.getByRole('dialog')).toBeVisible()
  })

  test('returns focus from the budget panel and restores the selected range', async ({ page }) => {
    await page.goto('/en-US/budgets')
    await expect(page.getByTitle('Including carryover · €420.00')).toBeVisible()
    await expect(page.getByText('50% of the limit')).toBeVisible()
    await expect(page.getByText('€220.00', { exact: true })).toBeVisible()
    const tile = page.getByRole('button', { name: /Details for .*Groceries/ }).first()
    await tile.press('Enter')
    await expect(page.getByRole('dialog')).toBeVisible()
    await expect(page).toHaveURL(/budget=/)
    await page.keyboard.press('Escape')
    await expect(tile).toBeFocused()
    await tile.click()
    await page
      .getByRole('dialog')
      .getByRole('button', { name: /Delete/ })
      .click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('alertdialog')).toBeHidden()
    await expect(tile).toBeVisible()
    await page.goto('/en-US/net-worth')
    await page.getByRole('button', { name: 'Six months' }).click()
    await page.getByTitle('Show as table').click()
    await expect(page.getByRole('row')).toHaveCount(7)
    await page.getByRole('button', { name: 'All', exact: true }).click()
    await expect(page).toHaveURL(/range=all/)
    await page.reload()
    await page.getByTitle('Show as table').click()
    await expect(page.getByRole('row')).toHaveCount(26)
  })
  test.describe('at the turn of the UTC budget year', () => {
    test.use({ timezoneId: 'Europe/Berlin' })
    test('updates the limit and reset date when the budget month changes', async ({ page }) => {
      let month = '2026-12'
      await page.route(/\/v1\/budgets(\?.*)?$/, async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        for (const budget of data.items) {
          if (budget.period === 'monthly') Object.assign(budget, { from: month, to: month })
        }
        Object.assign(data.period, { month, running_month: month, from: `${month}-01`, to: `${month}-31` })
        await route.fulfill({ response, json: data })
      })
      await page.clock.setFixedTime(new Date('2027-01-01T00:30:00+01:00'))
      await page.goto('/en-US/budgets')
      await expect(page.getByText('Limit in December')).toBeVisible()
      await expect(page.getByText('until tomorrow')).toBeVisible()

      month = '2027-01'
      await page.clock.setFixedTime(new Date('2027-01-01T01:30:00+01:00'))
      await page.evaluate(() => document.dispatchEvent(new Event('visibilitychange')))
      await expect(page.getByText('Limit in January')).toBeVisible()
      await expect(page.getByText('until Feb 1, 2027')).toBeVisible()
    })
  })

  test('keeps an unvalued budget native and scopes warnings to its space', async ({ page }) => {
    await page.route('**/v1/budgets?*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      const space = new URL(route.request().url()).searchParams.get('space_id')
      if (space === personalSpace.id) {
        data.excluded_bookings = 1
        for (const row of data.items)
          if (row.space_id === space)
            Object.assign(row, { currency: 'USD', entered_currency: 'USD', missing_limit: true })
      }
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/budgets')
    const warning = page.getByText(/One booking has no exchange rate/)
    await expect(warning).toBeVisible()
    const link = page.getByRole('link', { name: /\$120.00 spent/ })
    await expect(link).toHaveAttribute('href', /currency=USD/)
    await expect(link).not.toHaveAttribute('href', /reporting=/)
    await page.getByLabel('Budgets of').selectOption({ label: 'Home' })
    await expect(page.getByRole('listitem').filter({ hasText: '€490.00 left' })).toBeVisible()
    await expect(warning).toHaveCount(0)
    await expect(page.getByText(/Some amounts have no exchange rate/)).toHaveCount(0)
  })

  for (const locale of ['en-US', 'de-DE']) {
    test('reloads unvalued recipient and project figures in ' + locale, async ({ page }) => {
      const id = sampleId(1003)
      const projectId = sampleId(800)
      let quoted = false
      await page.route('**/v1/transactions/' + id + '?*', async (route) => {
        const response = await route.fetch()
        await route.fulfill({
          response,
          json: {
            ...(await response.json()),
            amount: '-10.00',
            currency: 'USD',
            amount_eur: quoted ? '-8.00' : undefined,
          },
        })
      })
      await page.route('**/v1/recipients/' + id + '?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const transaction = { ...data.payments.items[0].transaction, amount: '-10.00', currency: 'USD' }
        await route.fulfill({
          response,
          json: {
            ...data,
            count: 1,
            total: quoted ? '-8.00' : '',
            excluded_bookings: quoted ? 0 : 1,
            months: [],
            payments: {
              items: [{ transaction, counted_amount: '-10.00', counted_eur: quoted ? '-8.00' : undefined }],
              next_cursor: null,
            },
          },
        })
      })
      await page.route('**/v1/projects/' + projectId + '?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        Object.assign(data.project, {
          budget: { amount: '125.00', currency: 'USD' },
          budget_eur: quoted ? '100.00' : undefined,
          budget_left: quoted ? '92.00' : null,
          spent: quoted ? [{ amount: '8.00', currency: 'EUR' }] : [],
          excluded_bookings: quoted ? 0 : 1,
        })
        await route.fulfill({ response, json: data })
      })
      const warning = page.getByText(
        /One booking has no exchange rate|Für einen Umsatz fehlt der Wechselkurs/,
      )
      for (const path of ['transactions/' + id, 'recipients/' + id, 'projects/' + projectId]) {
        quoted = false
        await page.goto('/' + locale + '/' + path)
        await expect(warning).toBeVisible()
        const main = page.getByRole(path.startsWith('transactions') ? 'dialog' : 'main')
        await expect(main).toContainText(path.startsWith('projects') ? /125[.,]00/ : /10[.,]00/)
        await expect(main).not.toContainText(/Nothing spent yet|Noch nichts ausgegeben/)
        quoted = true
        await page.reload()
        await expect(main).toContainText(/8[.,]00/)
        await expect(warning).toHaveCount(0)
      }
    })
  }

  test('shows the budgets and opens the list behind what is spent', async ({ page }) => {
    await page.goto('/en-US/budgets')
    const month = page.getByRole('region', { name: 'This month' })
    await expect(month.getByRole('listitem')).toHaveCount(2)
    const groceries = month.getByRole('listitem').filter({ hasText: 'Groceries' })
    await expect(groceries).toContainText('On track')
    await expect(groceries).toContainText('€200.00 left')
    await groceries.getByRole('button').click()
    const panel = page.getByRole('dialog')
    await expect(panel.getByText('Carried over from earlier months').locator('..')).toContainText('€20.00')
    await expect(panel.getByText('Expected by month end').locator('..')).toContainText('€250.00')
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    await expect(page).not.toHaveURL(/budget=/)
    await expect(month).toContainText('Tight')
    const year = page.getByRole('region', { name: 'This year' })
    await expect(year).toContainText('Over budget')
    await expect(year).toContainText('€12.50 over')
    await year.getByRole('button', { name: /Details for/ }).click()
    await expect(panel).toContainText('No expected end yet')
    await page.keyboard.press('Escape')
    await expect(panel).toBeHidden()
    await expect(page).not.toHaveURL(/budget=/)
    await expectAccessible(page)

    await groceries.getByRole('link', { name: /€120.00 spent/ }).click()
    await expect(page).toHaveURL(/\/statistics\/transactions\?.*view=person/)
    await expect(page).toHaveURL(/category_id=.+&category_id=/)
    await expect(page).toHaveURL(/figure=spending/)
  })

  test('offers no list for a budget without spending', async ({ page }) => {
    await page.route('**/v1/budgets?*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.items[0].spent = '0.00'
      await route.fulfill({ response, json: data })
    })
    await page.goto('/en-US/budgets')
    const amount = page.getByRole('listitem').filter({ hasText: 'Groceries' }).getByRole('link')
    await expect(amount).toBeDisabled()
    await expect(amount).toHaveAccessibleName('€0.00')
  })

  test('switches to the budgets of the household', async ({ page }) => {
    await page.goto('/en-US/budgets')
    await page.getByLabel('Budgets of').selectOption({ label: 'Home' })
    await expect(page.getByRole('listitem').filter({ hasText: '€490.00 left' })).toBeVisible()
    await expect(page.getByRole('region', { name: 'This year' })).toHaveCount(0)
    await page.reload()
    await expect(page.getByRole('link', { name: /€410.00 spent/ })).toHaveAttribute('href', /view=household/)
  })

  test('adds, changes and deletes a budget', async ({ page, request }) => {
    await page.goto('/en-US/budgets')
    await page.getByRole('button', { name: 'Create budget' }).first().click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: 'Create budget' }).click()
    await expect(dialog.getByText('Choose a category.')).toBeVisible()
    await expect(dialog.getByLabel('Currency')).toHaveValue('EUR')
    await expectAccessible(page)
    await dialog.getByLabel('Category').selectOption({ label: 'Living' })
    await dialog.getByLabel('Limit').fill('750')
    await dialog.getByLabel('Carry over what is left').check()
    await dialog.getByRole('button', { name: 'Create budget' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toMatchObject({ amount: '750', period: 'monthly', carry_over: true })
    const item = page
      .getByRole('listitem')
      .filter({ has: page.getByRole('heading', { name: 'Details for Living', exact: true }) })
    await expect(item).toContainText('€750.00 left')

    await item.getByRole('button').click()
    await page.getByRole('button', { name: 'Change Living', exact: true }).click()
    await expect(dialog.getByLabel('Category')).toHaveCount(0)
    await dialog.getByLabel('Limit').fill('800')
    await dialog.getByLabel('Carry over what is left').uncheck()
    await dialog.getByRole('button', { name: 'Save' }).click()
    await expect(dialog).toBeHidden()
    expect(await sent(request)).toEqual({ amount: '800', carry_over: false })

    await item.getByRole('button').click()
    await page.getByRole('button', { name: 'Delete Living', exact: true }).click()
    const ask = page.getByRole('alertdialog')
    await expect(ask).toContainText('Your transactions stay.')
    await ask.getByRole('button', { name: 'Delete budget' }).click()
    await expect(item).toHaveCount(0)
  })

  test('offers to create a budget when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/budgets')
    await expect(page.getByText('No budget yet')).toBeVisible()
    await expectAccessible(page)
  })

  test.describe('when the budgets do not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/budgets')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'This month' })).toBeVisible()
    })
  })

  for (const [locale, carry, interest, tax] of [
    ['en-US', 'Carried over from earlier months', 'Expected interest after tax', 'Estimated tax'],
    ['de-DE', 'Übertrag aus Vormonaten', 'Erwartete Zinsen nach Steuern', 'Geschätzte Steuer'],
  ] as const) {
    test(`shows carryover and taxed interest as separate rows in ${locale}`, async ({ page, request }) => {
      await mock(request, 'report-carry')
      await page.setViewportSize({ width: 360, height: 800 })
      const panel = page.getByRole('dialog')
      await page.goto(`/${locale}/budgets`)
      await page
        .getByRole('button', { name: /Lebensmittel/ })
        .first()
        .click()
      await expect(panel.getByText(carry).locator('..').locator('dd')).toContainText('20')
      await expectNoSidewaysScroll(page)
      await page.goto(`/${locale}/goals`)
      await page.getByRole('button', { name: /Sommerurlaub/ }).click()
      await expect(panel.getByText(interest).locator('..').locator('dd')).toContainText('45')
      await expect(panel.getByText(tax).locator('..').locator('dd')).toContainText('15')
      await expectNoSidewaysScroll(page)
    })
  }

  test.describe('while account names are unavailable', () => {
    test.use({ allowStatuses: [401, 500] })
    test('keeps linked savings distinct from manual zero and unknown balances', async ({ page }) => {
      const gate = Promise.withResolvers<boolean>()
      await page.route(/\/v1\/accounts(\?.*)?$/, async (route) => {
        await gate.promise
        await route.fulfill({
          status: 500,
          contentType: 'application/problem+json',
          json: { title: 'Internal error', status: 500, code: 'internal' },
        })
      })
      await page.route(/\/v1\/goals(\?.*)?$/, async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        Object.assign(data.items[0], { saved: '0.00' })
        Object.assign(data.items[1], { state: 'unknown', saved: null })
        await route.fulfill({ response, json: data })
      })
      await page.goto('/en-US/goals')
      const list = page.getByRole('main').getByRole('listitem')
      const manual = list.filter({ hasText: 'Summer holiday' })
      await expect(manual).toContainText('Manual savings')
      await expect(manual.locator('rect[width="0%"]')).toHaveCount(1)
      const linked = list.filter({ hasText: 'Emergency fund' })
      await expect(linked).toContainText('Loading')
      await expect(linked).toContainText('Balance unknown')
      await expect(linked.locator('svg rect[width="100%"]')).toHaveCount(0)
      await linked.getByRole('button').click()
      const panel = page.getByRole('dialog')
      await expect(panel).toContainText('Loading')
      gate.resolve(true)
      await expect(panel).toContainText('Account name unavailable')
      await page.keyboard.press('Escape')
      await expect(linked).toContainText('Account name unavailable')
    })
  })

  test('shows the goals with the verdict of the forecast', async ({ page }) => {
    await page.goto('/en-US/goals')
    await expect(
      page.getByText('Your goals need €150.00 a month. The forecast expects €520.00 to be left.'),
    ).toBeVisible()
    const list = page.getByRole('main').getByRole('listitem')
    await expect(list.filter({ hasText: 'Summer holiday' })).toContainText('Save €150.00 a month')
    await expect(list.filter({ hasText: 'Emergency fund' })).toContainText('Reached')
    const unlinked = list.filter({ hasText: 'New bike' })
    await expect(unlinked).toContainText('No account linked')
    await expect(unlinked.locator('rect[width="0%"]')).toHaveCount(1)
    await unlinked.getByRole('button').click()
    await expect(page.getByRole('dialog')).toContainText('The account is no longer available.')
    await page.keyboard.press('Escape')
    await expectAccessible(page)
    await page.getByLabel('Goals of').selectOption({ label: 'Home' })
    await expect(page.getByText('That is not enough.')).toBeVisible()
    await page.getByRole('link', { name: /Show forecast/ }).click()
    await expect(page).toHaveURL(/\/forecast\?view=household&currency=EUR$/)
  })

  test.describe('with a taken account', () => {
    test.use({ allowStatuses: [401, 409] })
    test('adds and deletes a goal', async ({ page }) => {
      await page.goto('/en-US/goals')
      await page.getByRole('button', { name: 'Create goal' }).click()
      const dialog = page.getByRole('dialog')
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog.getByText('Enter a name.')).toBeVisible()
      await expect(dialog.getByText('Choose an account.')).toBeVisible()
      await dialog.getByLabel('Name').fill('Camera')
      await dialog.getByLabel('Amount to reach').fill('800')
      await dialog.getByLabel('Account', { exact: true }).selectOption({ label: 'Holiday savings' })
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog.getByText('This account already serves another goal.')).toBeVisible()
      await dialog.getByLabel('What is saved').selectOption({ label: 'Amount I enter' })
      await dialog.getByLabel('Saved so far').fill('200')
      await expectAccessible(page)
      await dialog.getByRole('button', { name: 'Create goal' }).click()
      await expect(dialog).toBeHidden()
      const camera = page.getByRole('main').getByRole('listitem').filter({ hasText: 'Camera' })
      await expect(camera).toContainText('€200.00 saved of €800.00')
      await camera.getByRole('button').click()
      await page
        .getByRole('dialog')
        .getByRole('button', { name: /Delete/ })
        .click()
      await page.getByRole('alertdialog').getByRole('button', { name: 'Delete goal' }).click()
      await expect(camera).toHaveCount(0)
    })
  })

  test('offers to create a goal when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/goals')
    await expect(page.getByText('No savings goal yet')).toBeVisible()
    await expectAccessible(page)
  })

  test('draws both forecast bounds and the range key in full chart color', async ({ page }) => {
    await page.goto('/en-US/forecast')
    const chart = page.getByRole('img', { name: 'Line of the expected balance with its range' })
    await expect(chart).toBeVisible()
    const course = page.getByRole('region', { name: 'Balance over the next 12 months' })
    const legend = course.getByRole('list')
    for (const mode of ['light', 'dark'] as const) {
      await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
      await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
      const solid = await legend.locator('line').evaluate((line) => getComputedStyle(line).stroke)
      for (const [container, count] of [
        [chart, 2],
        [legend, 1],
      ] as const) {
        const bounds = container.locator('path').filter({ visible: true })
        await expect
          .poll(() =>
            bounds.evaluateAll((paths) =>
              paths
                .filter((path) => getComputedStyle(path).strokeDasharray !== 'none')
                .map((path) => {
                  const style = getComputedStyle(path)
                  return [style.stroke, style.strokeOpacity, style.opacity, style.strokeWidth]
                }),
            ),
          )
          .toEqual(Array(count).fill([solid, '1', '1', '2px']))
      }
    }
  })

  test('shows the forecast with its range and what it is based on', async ({ page }) => {
    await page.goto('/en-US/forecast')
    const main = page.getByRole('main')
    await page.getByText('How the monthly surplus works').click()
    await expect(main.getByText('Balance today')).toBeVisible()
    await expect(main.getByText('Left per month')).toBeVisible()
    await expect(main.getByText('Left after saving').locator('..')).toContainText('€220.00')
    await expect(main.getByRole('img', { name: 'Line of the expected balance with its range' })).toBeVisible()
    await expect(
      main.getByText('Averages of 12 full months and scheduled payments over the next 12 months.'),
    ).toBeVisible()
    const highlights = main.getByRole('region', { name: 'Payments due less often than monthly' })
    await expect(highlights.getByRole('listitem')).toHaveCount(2)
    await expect(highlights.getByRole('listitem').first()).toContainText('Annual insurance')
    await expect(highlights.getByRole('listitem').last()).toContainText('Annual bonus')
    await main.getByTitle('Show as table').click()
    await expect(main.getByRole('row')).toHaveCount(14)
    await main
      .getByText(/Payments due/)
      .first()
      .click()
    await expect(main.getByText(/Monthly salary/).first()).toBeVisible()
    const months = main.getByText(/Payments due/)
    await months.nth(1).click()
    await months.nth(3).click()
    await expect(main.getByText(/· Annual insurance/)).toBeVisible()
    await expect(main.getByText(/· Annual bonus/)).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Household', exact: true }).click()
    await expect(page).toHaveURL(/view=household/)
  })

  test('says why there is no forecast yet', async ({ page, request }) => {
    await mock(request, 'short-history')
    await page.goto('/en-US/forecast')
    await expect(page.getByText('No forecast yet.')).toBeVisible()
    await page.getByRole('link', { name: 'Review income suggestions' }).click()
    await expect(page).toHaveURL(/contracts.*currency=EUR/)
    await page.getByRole('button', { name: /Confirm New salary/ }).click()
    await page.getByRole('dialog').getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByRole('dialog')).toBeHidden()
    await page.goto('/en-US/forecast')
    await expect(page.getByRole('link', { name: 'Review income suggestions' })).toHaveCount(0)
    await expect(page.getByText('Balance today')).toBeVisible()
    await page.goto('/en-US/goals')
    await expect(page.getByText('the forecast needs at least 3 full months')).toBeVisible()
  })

  test('dismisses the suggested income in the German forecast on a phone', async ({ page, request }) => {
    await mock(request, 'short-history')
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.setViewportSize({ width: 360, height: 720 })
    await page.goto('/de-DE/forecast?view=person&currency=EUR')
    const hint = page.getByRole('link', { name: 'Vorgeschlagene Einnahmen prüfen' })
    await hint.press('Enter')
    await expect(page).toHaveURL(/de-DE\/contracts.*view=person.*currency=EUR/)
    await page.getByRole('button', { name: /Ausblenden New salary/ }).click()
    await expect(page.getByRole('button', { name: /New salary/ })).toHaveCount(0)
    await page.goto('/de-DE/forecast')
    await expect(page.getByText('Noch keine Prognose.')).toBeVisible()
    await expect(hint).toHaveCount(0)
    await expectAccessible(page)
  })

  test('leads from an empty forecast to the accounts', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/forecast')
    await expect(page.getByText('No account to forecast')).toBeVisible()
    await page.getByRole('link', { name: 'Go to accounts' }).click()
    await expect(page).toHaveURL('/en-US/accounts')
  })

  test.describe('when the forecast does not load', () => {
    test.use({ allowStatuses: [401, 500] })
    test('offers to try again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.goto('/en-US/forecast')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      await mock(request, 'recover')
      await retry.click()
      await expect(page.getByRole('heading', { level: 2, name: 'Per month' })).toBeVisible()
    })

    test('still shows the goals', async ({ page }) => {
      await page.route('**/v1/forecast*', (route) => route.fulfill({ status: 500 }))
      await page.goto('/en-US/goals')
      await expect(page.getByRole('heading', { level: 2, name: 'Summer holiday' })).toBeVisible()
    })
  })

  test('creates a project, adds a transaction, takes it out and closes it', async ({ page }) => {
    await page.goto('/en-US/projects')
    await expect(page.getByRole('link', { name: 'Summer trip' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: 'Create project' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Name').fill('Holiday')
    await dialog.getByLabel('Budget').fill('500')
    await dialog.getByRole('button', { name: 'Create project' }).click()
    await page.getByRole('link', { name: 'Holiday' }).click()
    await expect(page.getByText('No transaction is in this project.')).toBeVisible()

    await page.getByRole('link', { name: 'Choose transactions' }).click()
    await page.locator('[data-booking]').filter({ hasText: 'Corner Bakery' }).first().click()
    const detail = page.getByRole('dialog', { name: 'Corner Bakery' })
    await detail.getByRole('button', { name: 'Projects' }).click()
    await page.getByLabel('Your project').selectOption({ label: 'Holiday' })
    await page.getByRole('button', { name: 'Save' }).click()
    await expect(detail.getByText('Holiday')).toBeVisible()
    await detail.getByRole('button', { name: 'Close', exact: true }).click()
    await expectAccessible(page)

    await page.getByRole('link', { name: 'Projects', exact: true }).click()
    await page.getByRole('link', { name: 'Holiday' }).click()
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(1)
    await expect(page.getByRole('heading', { name: 'By category, EUR' })).toBeVisible()
    await expectAccessible(page)
    await page.getByRole('button', { name: /^Take out/ }).press('Enter')
    await expect(page.getByText('Nothing spent yet.')).toBeVisible()
    await expect(page.getByRole('heading', { level: 2, name: 'Transactions', exact: true })).toBeFocused()

    await page.getByRole('button', { name: 'Close', exact: true }).press('Enter')
    await expect(page.getByRole('button', { name: 'Reopen' })).toBeFocused()
    await expect(page.getByRole('link', { name: 'Choose transactions' })).toHaveCount(0)
    await page.getByRole('button', { name: 'Reopen' }).press('Enter')
    await expect(page.getByRole('button', { name: 'Close', exact: true })).toBeFocused()
  })

  test('returns to household projects from the detail page and after deletion', async ({ page }) => {
    await page.goto('/en-US/projects')
    const space = page.getByLabel('Projects of')
    await space.selectOption({ label: 'Home' })
    const project = page.getByRole('link', { name: 'Kitchen' })
    await project.click()
    await expect(page.getByRole('heading', { name: 'Kitchen', level: 1 })).toBeVisible()
    await page.getByRole('link', { name: 'All projects' }).press('Enter')
    await expect(space).toHaveValue(householdSpace.id)
    await expect(project).toBeVisible()

    await project.click()
    await page.getByRole('button', { name: 'Delete', exact: true }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete project' }).click()
    await expect(space).toHaveValue(householdSpace.id)
    await expect(page.getByText('No project yet')).toBeVisible()
    await expect(project).toHaveCount(0)
  })

  test('moves the focus to the next row after taking one out', async ({ page }) => {
    await page.goto('/en-US/transactions')
    for (const nth of [0, 1]) {
      await page
        .getByRole('list', { name: 'Booked' })
        .locator('[data-booking]')
        .nth(nth + 2)
        .click()
      const detail = page.getByRole('dialog').filter({ has: page.getByRole('button', { name: 'Projects' }) })
      await detail.getByRole('button', { name: 'Projects' }).click()
      await page.getByLabel('Your project').selectOption({ label: 'Summer trip' })
      await page.getByRole('button', { name: 'Save' }).click()
      await expect(detail.getByText('Summer trip')).toBeVisible()
      await detail.getByRole('button', { name: 'Close', exact: true }).click()
    }
    await page.goto('/en-US/projects/01970000-0000-7000-8000-000000000800')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(3)
    await rows
      .first()
      .getByRole('button', { name: /^Take out/ })
      .press('Enter')
    await expect(rows).toHaveCount(2)
    await expect(rows.first()).toBeFocused()
    // The last row has no next one, so the one before it takes the focus.
    await rows
      .last()
      .getByRole('button', { name: /^Take out/ })
      .press('Enter')
    await expect(rows).toHaveCount(1)
    await expect(rows.first()).toBeFocused()
  })

  test.describe('touch selection', () => {
    test.use({ hasTouch: true, viewport: { width: 360, height: 800 } })

    test('only a long press selects a booking through its mark', async ({ page }) => {
      await page.goto('/en-US/transactions')
      const row = page.getByRole('list', { name: 'Booked' }).getByRole('listitem').first()
      const box = row.getByRole('checkbox')
      const mark = row.getByTestId('booking-mark')
      await mark.scrollIntoViewIfNeeded()
      const { x, y } = await mark.evaluate((element) => {
        const rect = element.getBoundingClientRect()
        return { x: rect.x + rect.width / 2, y: rect.y + rect.height / 2 }
      })
      await page.touchscreen.tap(x, y)
      await expect(box).not.toBeChecked()

      const session = await page.context().newCDPSession(page)
      const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', offset = 0) =>
        session.send('Input.dispatchTouchEvent', {
          type,
          touchPoints: type === 'touchEnd' ? [] : [{ x, y: y + offset }],
        })
      await page.clock.install()
      await touch('touchStart')
      await touch('touchMove', -80)
      await page.clock.fastForward(600)
      await touch('touchEnd')
      await expect(box).not.toBeChecked()
      await expect(page).toHaveURL('/en-US/transactions')

      await page.reload()
      await mark.scrollIntoViewIfNeeded()
      await touch('touchStart')
      await page.clock.fastForward(600)
      await touch('touchEnd')
      await expect(box).toBeChecked()
      await expect(page).toHaveURL('/en-US/transactions')
    })
  })

  test('cancels selection on scroll and keeps a long press on the list', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto('/en-US/transactions')
    const row = page.getByRole('list', { name: 'Booked' }).getByRole('listitem').first()
    const box = row.getByRole('checkbox')
    const link = row.locator('[data-booking]')
    await expect(box).toBeVisible()
    await page.clock.install()
    await link.dispatchEvent('pointerdown', { pointerType: 'touch' })
    await link.dispatchEvent('pointercancel', { pointerType: 'touch' })
    await page.clock.fastForward(600)
    await expect(box).not.toBeChecked()
    await link.dispatchEvent('pointerdown', { pointerType: 'touch' })
    await page.clock.fastForward(600)
    await link.dispatchEvent('pointerup', { pointerType: 'touch' })
    await link.dispatchEvent('click', { detail: 1 })
    await expect(box).toBeChecked()
    await expect(page).toHaveURL('/en-US/transactions')
    await page.getByRole('button', { name: 'Clear selection' }).click()
    await expect(box).not.toBeChecked()
    await box.press('Space')
    await expect(box).toBeChecked()
  })

  test('adds and takes out several shown transactions at once', async ({ page }) => {
    await page.goto('/en-US/transactions')
    const rows = page.getByRole('list', { name: 'Booked' }).getByRole('listitem')
    await expect(rows).toHaveCount(50)
    await page.getByRole('button', { name: 'Filters', exact: true }).click()
    await page.getByRole('button', { name: 'Select transactions' }).click()
    await page.getByRole('checkbox', { name: 'Select all shown (50)' }).check()
    await page.getByRole('button', { name: 'Add to project', exact: true }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
    await expectAccessible(page)
    await dialog.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'Kitchen' })).toContainText(
      'not from a household account',
    )
    await expect(page.getByRole('checkbox', { name: 'Select all shown (50)' })).toBeFocused()

    await page.getByRole('checkbox', { name: 'Select all shown (50)' }).check()
    await page.getByRole('button', { name: 'Take out of project' }).click()
    await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
    await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
    await expect(page.getByRole('status').filter({ hasText: 'taken out of Kitchen' })).toBeVisible()
  })

  test.describe('with a selection above one request', () => {
    test.use({ allowStatuses: [401, 409, 500] })

    const kitchen = '01970000-0000-7000-8000-000000000801'
    const cors = () => ({
      'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
      'Access-Control-Allow-Credentials': 'true',
    })

    // 150 rows, so that a save takes two requests. The first one stores 100, and `second` answers the
    // next one. Rows to take out start with their first 100 in the project.
    async function selectAll(page: Page, action: 'add' | 'remove', second: (route: Route) => Promise<void>) {
      let requests = 0
      await page.route('**/v1/transactions?*', async (route) => {
        const response = await route.fetch()
        const body = await response.json()
        const items = Array.from({ length: 150 }, (_, n) => ({
          ...body.items[0],
          id: `01970000-0000-7000-9000-${String(n).padStart(12, '0')}`,
          project_ids: action === 'remove' && requests === 0 && n < 100 ? [kitchen] : [],
        }))
        await route.fulfill({ response, json: { items, next_cursor: null } })
      })
      await page.route(`**/v1/projects/*/${action}-transactions`, async (route) => {
        requests++
        if (requests === 2) return second(route)
        const changed = (route.request().postDataJSON().transaction_ids as string[]).length
        await route.fulfill({ headers: cors(), json: { changed, moved: 0, skipped: [] } })
      })
      await page.goto('/en-US/transactions')
      await page.getByRole('button', { name: 'Filters', exact: true }).click()
      await page.getByRole('button', { name: 'Select transactions' }).click()
      await page.getByRole('checkbox', { name: 'Select all shown (150)' }).check()
      const title = action === 'add' ? 'Add to project' : 'Take out of project'
      await page.getByRole('button', { name: title, exact: true }).click()
    }

    const fail = (status: number, code: string) => (route: Route) =>
      route.fulfill({ status, headers: cors(), json: { title: 'x', status, code } })

    test('reports what is stored when the project was closed meanwhile', async ({ page }) => {
      await selectAll(page, 'add', async (route) => {
        await page.request.post(`${appOrigin}/v1/projects/${kitchen}/close`, {
          headers: { 'X-CSRF-Token': csrfValue },
        })
        await fail(409, 'project_closed')(route)
      })
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      const reread = page.waitForResponse((response) => {
        const url = new URL(response.url())
        return (
          url.pathname === '/v1/projects' &&
          url.searchParams.get('limit') === '200' &&
          url.searchParams.get('reporting') === 'EUR'
        )
      })
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await reread
      await expect(dialog.getByRole('alert')).toBeVisible()
      await expect(dialog.getByLabel('Project')).toHaveValue(kitchen)
      await dialog.getByRole('button', { name: 'Cancel' }).click()
      await expect(page.getByText('100 transactions added to Kitchen.')).toBeVisible()
    })

    test('reports what is stored when another project is chosen', async ({ page }) => {
      await selectAll(page, 'add', fail(500, 'internal'))
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await expect(dialog.getByRole('alert')).toBeVisible()
      await dialog.getByLabel('Project').selectOption({ label: 'Summer trip' })
      await dialog.getByRole('button', { name: 'Add', exact: true }).click()
      await expect(page.getByText('100 transactions added to Kitchen.')).toBeVisible()
      await expect(page.getByText('150 transactions added to Summer trip.')).toBeVisible()
    })

    test('takes out the rest when no row of it is in the project', async ({ page }) => {
      await selectAll(page, 'remove', fail(500, 'internal'))
      const dialog = page.getByRole('dialog')
      await dialog.getByLabel('Project').selectOption({ label: 'Home: Kitchen' })
      await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
      await expect(dialog.getByRole('alert')).toBeVisible()
      await expect(dialog.getByLabel('Project')).toHaveValue(kitchen)
      await dialog.getByRole('button', { name: 'Take out', exact: true }).click()
      await expect(page.getByText('150 transactions taken out of Kitchen.')).toBeVisible()
    })
  })

  test('offers to create a project when there is none', async ({ page, request }) => {
    await mock(request, 'empty')
    await page.goto('/en-US/projects')
    await expect(page.getByText('No project yet')).toBeVisible()
  })

  test.describe('without an answer of the API', () => {
    test.use({ allowStatuses: [401, 500] })

    test('offers to load the projects again', async ({ page, request }) => {
      await mock(request, 'fail')
      await page.route('**/v1/projects*', (route) =>
        route.fulfill({
          status: 500,
          headers: {
            'Access-Control-Allow-Origin': process.env.E2E_APP_ORIGIN!,
            'Access-Control-Allow-Credentials': 'true',
          },
          json: { title: 'x', status: 500, code: 'internal' },
        }),
      )
      await page.goto('/en-US/projects')
      await expect(page.getByRole('button', { name: 'Try again' })).toBeVisible()
    })
  })

  test.describe('on a phone', () => {
    test.use({ viewport: { width: 360, height: 800 } })

    test('shows an answer without scrolling sideways', async ({ page, request }) => {
      await mock(request, 'ask-on')
      await page.goto('/de-DE/questions')
      await page.getByLabel('Deine Frage').fill('Was haben Lebensmittel gekostet?')
      await page.getByRole('button', { name: 'Fragen', exact: true }).click()
      await expect(page.getByRole('heading', { level: 3 })).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
    test('fits the depots without scrolling sideways', async ({ page, request }) => {
      await mock(request, 'depots')
      await page.goto('/de-DE/connections')
      await page.getByRole('button', { name: 'Depot Parqet' }).click()
      await page.getByLabel('Client-ID').fill('client-tr')
      await page.getByRole('button', { name: 'Parqet verbinden' }).click()
      await page.getByRole('button', { name: 'Trade Republic' }).click()
      await expect(page.getByRole('switch', { name: 'Trade Republic Depot' })).toBeChecked()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      await page.goto('/de-DE/accounts/01970000-0000-7000-8000-000000000111')
      await expect(page.getByText('US0000000002')).toBeVisible()
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
    })
    for (const locale of ['en-US', 'de-DE']) {
      test(`no page scrolls sideways in ${locale}`, async ({ page }) => {
        // This loads many pages one after the other.
        test.setTimeout(180_000)
        for (const path of [
          '',
          '/accounts',
          `/accounts/${joint}`,
          `/accounts/${savings}`,
          `/import/${savings}`,
          '/transactions',
          '/taxes',
          '/statistics',
          '/statistics?view=household&compare=average',
          '/statistics/transactions?currency=EUR&figure=spending',
          '/net-worth',
          '/forecast',
          '/contracts',
          '/budgets',
          '/goals',
          '/projects',
          '/projects/01970000-0000-7000-8000-000000000800',
          '/categories',
          '/rules',
          '/questions',
          '/household',
          '/connections',
          '/settings',
          '/settings?tab=ai',
          '/account?panel=delete',
        ]) {
          await page.goto(`/${locale}${path}`)
          if (path === '/account?panel=delete') await expect(page.getByRole('dialog')).toBeVisible()
          else await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
          await page.waitForLoadState('load')
          await expect(page.locator('[aria-busy="true"]')).toHaveCount(0)
          await expect(page.locator('[data-slot=skeleton]').filter({ visible: true })).toHaveCount(0)
          await expectNoSidewaysScroll(page)
          await page.evaluate(async () => {
            document.documentElement.style.fontSize = '200%'
            await document.fonts.ready
          })
          await test.step(`check ${path || '/'} at 200% text size`, async () => {
            await expectNoSidewaysScroll(page)
          })
        }
      })
      for (const path of [
        '/net-worth',
        '/forecast',
        '/contracts',
        '/budgets',
        '/goals',
        '/projects',
        '/projects/01970000-0000-7000-8000-000000000800',
        '/categories',
        '/rules',
        '/connections',
      ]) {
        test(`checks accessibility on ${path} in ${locale}`, async ({ page }) => {
          await page.goto(`/${locale}${path}`)
          await expect(page.getByRole('heading', { level: 2 }).first()).toBeVisible()
          await expectAccessible(page)
        })
      }
    }

    test('opens the menu and closes it after a choice', async ({ page }) => {
      await page.goto('/en-US')
      await page.getByRole('button', { name: 'Toggle the sidebar' }).click()
      const menu = page.getByRole('dialog')
      await expect(menu.getByRole('link', { name: /Imprint/ })).toBeVisible()
      await expectVersion(page, 'en-US')
      await menu.getByRole('link', { name: 'Household' }).click()
      await expect(menu).toBeHidden()
      await expect(page).toHaveURL('/en-US/household')
    })
  })
})

test.describe('installable app', () => {
  test('offers a manifest with icons that load', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US')
    const href = await page.locator('link[rel="manifest"]').getAttribute('href')
    const touch = await page.locator('link[rel="apple-touch-icon"]').getAttribute('href')
    const manifest = await (await page.request.get(href!)).json()
    expect(manifest).toMatchObject({
      name: 'Cashflut',
      display: 'standalone',
      start_url: './',
      scope: './',
      theme_color: '#296944',
      background_color: '#ffffff',
    })
    const base = new URL(href!, page.url())
    for (const src of [...manifest.icons.map((icon: { src: string }) => icon.src), touch!]) {
      const response = await page.request.get(new URL(src, base).href)
      expect(response.headers()['content-type'], src).toBe('image/png')
    }
    expect(await page.evaluate(() => navigator.serviceWorker.getRegistrations())).toEqual([])
  })
})

test.describe('a new version', () => {
  // The reload of the second test meets one page file that is gone.
  test.use({ allowStatuses: [401, 404] })

  test('leaves the field that somebody types in alone and says so', async ({ page, context }) => {
    await signIn(context)
    await page.clock.install()
    await page.goto('/en-US/transactions')
    const search = page.getByRole('searchbox')
    await expect(search).toBeVisible()
    await page.route('**/_nuxt/builds/latest.json*', (route) =>
      route.fulfill({ json: { id: 'new', timestamp: 1 } }),
    )
    // Two steps: Nuxt starts its hourly timer only when the page is idle.
    await page.clock.fastForward(5000)
    await page.clock.fastForward('01:01:00')
    await expect(page.getByText('A new version is ready.')).toBeVisible()
    await search.pressSequentially('bread')
    // The search puts the term into the address. That must not reload the page.
    await page.clock.fastForward(2000)
    await expect(page).toHaveURL(/bread/)
    await expect(search).toBeFocused()
    await expect(search).toHaveValue('bread')
    await expect(page.getByRole('button', { name: 'Reload' })).toBeVisible()
  })

  test('loads the target anew when its page file is gone', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US')
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await page.waitForLoadState('networkidle')
    await page.evaluate(() => Object.assign(window, { before: true }))
    // Nuxt has fetched the pages of the visible links already. The settings are behind a menu.
    // Both menu links can prefetch chunks. The old build stays gone until a document reload.
    let reloaded = false
    page.on('request', (request) => {
      if (request.resourceType() === 'document') reloaded = true
    })
    await page.route('**/_nuxt/*.js', (route) => {
      return !reloaded ? route.fulfill({ status: 404 }) : route.continue()
    })
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Settings' }).click()
    await expect(page.getByRole('heading', { level: 1, name: 'Settings' })).toBeVisible()
    await expect(page).toHaveURL(/\/en-US\/settings$/)
    expect(await page.evaluate(() => 'before' in window)).toBe(false)
  })
})

test.describe('notifications', () => {
  // The browser of the test has no push service, so the push manager is a stand-in that keeps the
  // subscription across a reload.
  test.beforeEach(async ({ context }) => {
    await signIn(context)
    await context.grantPermissions(['notifications'])
    await context.addInitScript(() => {
      const current = () => {
        const stored = localStorage.getItem('e2e-push')
        if (!stored) return null
        return {
          options: { applicationServerKey: new Uint8Array(JSON.parse(stored) as number[]).buffer },
          toJSON: () => ({ endpoint: 'https://push.example.com/a', keys: { p256dh: 'p', auth: 'a' } }),
          unsubscribe: async () => localStorage.removeItem('e2e-push') === undefined,
        }
      }
      PushManager.prototype.getSubscription = async () => current() as unknown as PushSubscription
      PushManager.prototype.subscribe = async (options) => {
        const key = options!.applicationServerKey as Uint8Array
        localStorage.setItem('e2e-push', JSON.stringify([...key]))
        return current() as unknown as PushSubscription
      }
      Object.defineProperty(Notification, 'permission', { get: () => 'granted' })
      Notification.requestPermission = async () => 'granted'
    })
  })

  const device = (page: Page) => page.evaluate(() => localStorage.getItem('cashflut-push-subscription'))

  test('switches on and off for this device', async ({ page }) => {
    await page.goto('/en-US/settings')
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await expect(toggle).not.toBeChecked()
    await toggle.click()
    await expect(toggle).toBeChecked()
    expect(await device(page)).toContain('en-US')
    await page.reload()
    await expect(toggle).toBeChecked()
    await expectAccessible(page)
    await toggle.click()
    await expect(toggle).not.toBeChecked()
    expect(await device(page)).toBeNull()
  })

  for (const colorScheme of ['light', 'dark'] as const)
    test('draws a line over every settings row in the ' + colorScheme + ' theme', async ({ page }) => {
      await page.emulateMedia({ colorScheme })
      await page.goto('/en-US/settings')
      const rows = page.locator('[data-layout-settings-row]')
      await expect(rows).toHaveCount(9)
      const lines = await rows.evaluateAll((elements) =>
        elements.map((row) => {
          const style = getComputedStyle(row)
          const card = row.closest('[data-slot=card]')!
          return {
            line: style.borderTopWidth + ' ' + style.borderTopStyle,
            color: style.borderTopColor === getComputedStyle(card).borderTopColor,
            inset: card.clientWidth - row.clientWidth,
          }
        }),
      )
      expect(lines).toEqual(lines.map(() => ({ line: '1px solid', color: true, inset: 0 })))
    })

  test('keeps a German amount for retry when a blur save fails', async ({ page, allowStatuses }) => {
    allowStatuses.push(503)
    await page.goto('/de-DE/settings')
    const amount = page.locator('#threshold')
    await expect(amount).toHaveValue('0,00')
    await page.route(
      '**/v1/push/settings',
      (route) =>
        route.fulfill({
          status: 503,
          contentType: 'application/problem+json',
          json: { code: 'unavailable', status: 503 },
        }),
      { times: 1 },
    )
    await amount.fill('19,25')
    const failed = page.waitForResponse((r) => r.status() === 503)
    await amount.blur()
    await failed
    await expect(amount).toHaveValue('19,25')
    await amount.focus()
    const saved = page.waitForResponse((r) => r.request().method() === 'PATCH' && r.ok())
    await amount.blur()
    expect((await saved).request().postDataJSON()).toEqual({ low_leftover_below: '19.25' })
    await page.reload()
    await expect(amount).toHaveValue('19,25')
  })

  test('keeps what the person hears about', async ({ page }) => {
    await page.goto('/en-US/settings')
    const group = page.getByRole('group', { name: 'What you hear about' })
    const double = group.getByRole('switch', { name: 'Possible duplicate' })
    const depositEnding = group.getByRole('switch', { name: 'Fixed-term deposit ends soon' })
    const offerEnding = group.getByRole('switch', { name: 'Promotional rate ends soon' })
    const amount = group.getByLabel('Warn when less than this amount is left')
    await expect(group.getByRole('switch')).toHaveCount(8)
    await expect(depositEnding).toBeChecked()
    await expect(offerEnding).toBeChecked()
    await expect(amount).toHaveValue('0.00')
    await double.click()
    await expect(double).not.toBeChecked()
    await depositEnding.click()
    await expect(depositEnding).not.toBeChecked()
    await amount.fill('-1')
    await amount.blur()
    await expect(group.getByText('Enter an amount of 0 or more, such as 100.')).toBeVisible()
    await amount.fill('250.50')
    await offerEnding.click()
    await expect(offerEnding).not.toBeChecked()
    await page.getByRole('link', { name: 'AI', exact: true }).click()
    await page.getByRole('link', { name: 'Notifications', exact: true }).click()
    await expect(amount).toHaveValue('250.50')
    await expect(page.getByText('The amount is saved.')).toBeVisible()
    await page.reload()
    await expect(double).not.toBeChecked()
    await expect(depositEnding).not.toBeChecked()
    await expect(offerEnding).not.toBeChecked()
    await expect(amount).toHaveValue('250.50')
    await expectAccessible(page)
  })

  test('ends on the device with the sign-out', async ({ page }) => {
    await page.goto('/en-US/settings')
    const toggle = page.getByRole('switch', { name: 'Notify me on this device' })
    await toggle.click()
    await expect(toggle).toBeChecked()
    const deleted = page.waitForRequest(
      (request) => request.method() === 'DELETE' && request.url().includes('/v1/push/subscriptions/'),
    )
    await page.getByRole('button', { name: /^Alex/ }).click()
    await page.getByRole('menuitem', { name: 'Sign out' }).click()
    await deleted
    await expect(page).toHaveURL(/sign-in/)
    expect(await device(page)).toBeNull()
  })
})

test.describe('logos', () => {
  test.beforeEach(({ context }) => signIn(context))

  const logoOf = (row: Locator) => row.locator('[data-slot="bank-logo"]').first()
  const size = async (field: Locator) => {
    const box = await field.boundingBox()
    return [box?.width, box?.height]
  }
  /** A field shows a picture that has loaded, the icon, or these two letters. */
  async function expectLogo(row: Locator, kind: 'picture' | 'icon' | { letters: string }) {
    const field = logoOf(row)
    await field.scrollIntoViewIfNeeded()
    if (kind === 'picture') await expect(field.locator('img')).toHaveCSS('opacity', '1')
    else await expect(field.locator('img')).toHaveCount(0)
    await expect(field.locator('svg')).toHaveCount(kind === 'icon' ? 1 : 0)
    await expect(field).toHaveText(typeof kind === 'string' ? '' : kind.letters)
    expect(await size(field)).toEqual([40, 40])
  }

  for (const locale of ['en-US', 'de-DE'] as const) {
    test(`show in the list with one height in ${locale}`, async ({ page, request }) => {
      const origins = new Set<string>()
      page.on('request', (sent) => origins.add(new URL(sent.url()).origin))
      await page.setViewportSize({ width: 1280, height: 900 })
      await page.goto(`/${locale}/accounts`)
      const row = (name: string) => page.getByRole('listitem').filter({ hasText: name })
      // Without the line between two rows, which the last row does not have.
      const height = (item: Locator) => item.evaluate((element) => element.clientHeight)
      const [shown, other] = [row('Everyday account'), row('Holiday savings')]
      await expectLogo(shown, 'picture')
      const expected = await height(shown)
      // Without a logo, and then with one that is no picture.
      await expectLogo(other, { letters: 'HO' })
      expect(await height(other)).toBe(expected)
      await mock(request, 'broken-logo')
      const answered = page.waitForResponse(`**/v1/bank-logos/${brokenLogo}/content`)
      await page.reload()
      await answered
      await expectLogo(other, { letters: 'HO' })
      expect(await height(other)).toBe(expected)
      await expectAccessible(page)
      await page.setViewportSize({ width: 360, height: 800 })
      await expectNoSidewaysScroll(page)
      // The page of the account and its connection show the same logo.
      await page.getByRole('link', { name: 'Everyday account' }).click()
      await expect(page.getByRole('heading', { level: 1, name: 'Everyday account' })).toBeVisible()
      await expectLogo(page.getByRole('main'), 'picture')
      await expectNoSidewaysScroll(page)
      await page.goto(`/${locale}/connections`)
      await expectLogo(page.getByRole('article').filter({ hasText: 'Demo Bank' }), 'picture')
      await expectLogo(page.getByRole('article').filter({ hasText: 'Sample Savings Bank' }), {
        letters: 'SA',
      })
      await expectNoSidewaysScroll(page)
      expect([...origins]).toEqual([appOrigin])
    })
  }

  for (const [locale, texts] of [
    [
      'en-US',
      {
        open: 'Choose logo',
        bank: 'Bank',
        missing: 'Choose a bank first.',
        save: 'Use this bank',
        removeBank: 'Remove bank',
        upload: 'Upload a picture',
        unsupported: /no PNG or JPEG/,
        tooLarge: /larger than 1 MB/,
        remove: 'Remove picture',
        question: 'Remove the picture?',
      },
    ],
    [
      'de-DE',
      {
        open: 'Logo wählen',
        bank: 'Bank',
        missing: 'Wähle zuerst eine Bank.',
        save: 'Diese Bank verwenden',
        removeBank: 'Bank entfernen',
        upload: 'Bild hochladen',
        unsupported: /kein PNG oder JPEG/,
        tooLarge: /größer als 1 MB/,
        remove: 'Bild entfernen',
        question: 'Bild entfernen?',
      },
    ],
  ] as const) {
    test.describe(`on an account without a connection in ${locale}`, () => {
      test.use({ allowStatuses: [401, 422] })
      test('come from a bank or a picture', async ({ page, request }) => {
        await page.setViewportSize({ width: 360, height: 800 })
        await page.goto(`/${locale}/accounts/${savings}`)
        await expectLogo(page.getByRole('main'), { letters: 'HO' })
        await page.getByRole('button', { name: texts.open }).click()
        const dialog = page.getByRole('dialog', { name: texts.open })
        await dialog.getByRole('button', { name: texts.save }).click()
        await expect(dialog.getByText(texts.missing)).toBeVisible()

        const bank = dialog.getByRole('combobox', { name: texts.bank, exact: true })
        await bank.fill('bank')
        const list = page.getByRole('listbox')
        await expectLogo(list.getByRole('option', { name: 'Regionalbank 0000' }), 'icon')
        await bank.fill('sample')
        await expectLogo(list.getByRole('option', { name: 'Sample Savings Bank' }), 'icon')
        await bank.fill('demo')
        await expectLogo(list.getByRole('option', { name: 'Demo Bank' }), 'picture')
        await list.getByRole('option', { name: 'Demo Bank' }).click()
        await expect(dialog.getByText(texts.missing)).toBeHidden()
        await dialog.getByRole('button', { name: texts.save }).click()
        await expect(dialog.getByRole('button', { name: texts.removeBank })).toBeVisible()
        expect(await sent(request)).toEqual({ institution: { name: 'Demo Bank', country: 'DE' } })
        await expectLogo(dialog, 'picture')

        const file = dialog.getByLabel(texts.upload)
        const give = (name: string, mimeType: string, buffer: Buffer) =>
          file.setInputFiles({ name, mimeType, buffer })
        await give('a.pdf', 'application/pdf', Buffer.from('%PDF-1.7'))
        await expect(dialog.getByText(texts.unsupported)).toBeVisible()
        await give('a.png', 'image/png', Buffer.alloc(1024 * 1024 + 1))
        await expect(dialog.getByText(texts.tooLarge)).toBeVisible()
        await give('a.png', 'image/png', Buffer.from('an invented picture'))
        const removal = dialog.getByRole('button', { name: texts.remove })
        await expect(removal).toBeVisible()
        await expect(dialog.getByText(texts.tooLarge)).toBeHidden()
        await expectAccessible(page)
        await expectNoSidewaysScroll(page)

        await removal.click()
        const question = page.getByRole('alertdialog', { name: texts.question })
        await question.getByRole('button', { name: texts.remove }).click()
        await expect(removal).toBeHidden()
        await dialog.getByRole('button', { name: texts.removeBank }).click()
        await expect(dialog.getByRole('button', { name: texts.removeBank })).toBeHidden()
        expect(await sent(request)).toEqual({ clear_institution: true })
        await page.keyboard.press('Escape')
        await expect(dialog).toBeHidden()
        await expectLogo(page.getByRole('main'), { letters: 'HO' })

        await page.getByRole('button', { name: texts.open }).click()
        await dialog.getByRole('button', { name: texts.save }).click()
        await expect(dialog.getByText(texts.missing)).toBeVisible()
        expect(await sent(request)).toEqual({ clear_institution: true })
      })
    })
  }

  test('show in the panel of the shares', async ({ page }) => {
    await page.goto('/en-US/accounts')
    await page.getByRole('link', { name: 'Joint account' }).click()
    await page.getByRole('button', { name: 'Change shares' }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByLabel('Share of Alex in percent').fill('40')
    await expect(dialog.getByRole('heading', { name: 'Applies to' })).toBeVisible()
    await expectLogo(dialog, { letters: 'JO' })
  })

  test('say what is missing without an application and a file store', async ({ page, request }) => {
    await mock(request, 'no-application')
    await mock(request, 'no-files')
    await page.goto(`/en-US/accounts/${savings}`)
    await page.getByRole('button', { name: 'Choose logo' }).click()
    const dialog = page.getByRole('dialog', { name: 'Choose logo' })
    await expect(dialog.getByText(/add your own application/)).toBeVisible()
    await expect(dialog.getByRole('link', { name: 'Go to Connections' })).toBeVisible()
    await expect(dialog.getByText(/has no file store/)).toBeVisible()
    await expect(dialog.getByRole('combobox')).toHaveCount(0)
    await expect(dialog.getByLabel('Upload a picture')).toHaveCount(0)
    await expectAccessible(page)
  })

  test('let a connected account only lose an old picture', async ({ page, request }) => {
    const everyday = '01970000-0000-7000-8000-000000000101'
    await page.goto(`/en-US/accounts/${everyday}`)
    await expect(page.getByRole('button', { name: 'Edit account' })).toBeVisible()
    await expect(page.getByRole('button', { name: 'Choose logo' })).toHaveCount(0)
    await mock(request, 'connected-picture')
    await page.reload()
    await page.getByRole('button', { name: 'Choose logo' }).click()
    const dialog = page.getByRole('dialog', { name: 'Choose logo' })
    await expect(dialog.getByRole('combobox')).toHaveCount(0)
    await expect(dialog.getByLabel('Upload a picture')).toHaveCount(0)
    await dialog.getByRole('button', { name: 'Remove picture' }).click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Remove picture' }).click()
    await expect(dialog).toBeHidden()
    await expect(page.getByRole('button', { name: 'Choose logo' })).toHaveCount(0)
    await expectLogo(page.getByRole('main'), 'picture')
  })
})

test.describe('interest rates', () => {
  const sharedSavings = '01970000-0000-7000-8000-000000000104'

  test.beforeEach(async ({ page, request }) => {
    await signIn(page.context())
    await mock(request, 'interest-demo')
  })

  test('keeps the tax estimate for personal forecasts', async ({ page }) => {
    await page.goto('/en-US/settings')
    await page.getByText('Interest tax estimate', { exact: true }).click()
    const form = page.locator('form').filter({ has: page.getByRole('switch', { name: 'My share' }) })
    await form.getByRole('switch').click()
    await form.getByLabel(/Combined tax rate/).fill('25')
    await form.getByLabel(/Unused allowance/).fill('20')
    await form.getByRole('checkbox').click()
    await form.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('Interest tax settings saved.')).toBeVisible()
    await page.reload()
    await page.getByText('Interest tax estimate', { exact: true }).click()
    await expect(form.getByLabel(/Unused allowance/)).toHaveValue('20')
    await page.goto('/en-US/forecast')
    await page.getByText('How the monthly surplus works').click()
    await expect(page.getByRole('definition').filter({ hasText: /After estimated tax of/ })).toBeVisible()

    await page.goto('/en-US/settings')
    await page.getByText('Interest tax estimate', { exact: true }).click()
    await form.getByLabel(/Combined tax rate/).clear()
    await form.getByRole('switch').click()
    await form.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('Interest tax settings saved.')).toBeVisible()
    await page.reload()
    await page.getByText('Interest tax estimate', { exact: true }).click()
    await expect(form.getByRole('switch')).not.toBeChecked()
    await form.getByRole('switch').click()
    await expect(form.getByLabel(/Combined tax rate/)).toHaveValue('25')
    await expect(form.getByLabel(/Unused allowance/)).toHaveValue('20')
  })
  test('takes over a suggestion, edits, deletes and manually enters a rate', async ({ page }) => {
    await page.goto(`/en-US/accounts/${savings}`)
    await expect(page.getByRole('heading', { level: 2, name: 'Interest' })).toBeVisible()
    await expect(page.getByText('Your last interest payments fit 2%.')).toBeVisible()
    await expect(page.getByText('Estimate before tax', { exact: true })).toBeVisible()
    await expectAccessible(page)

    // Opening the suggestion fills the form without storing anything until saved.
    await page.getByRole('button', { name: 'Use suggestion' }).click()
    const dialog = page.getByRole('dialog', { name: 'Add interest rate' })
    await expect(dialog.getByLabel(/Interest rate/)).toHaveValue('2')
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.getByText('No interest rate entered yet.')).toBeVisible()

    // Saving stores the rate and shows the yearly estimate before tax.
    await page.getByRole('button', { name: 'Use suggestion' }).click()
    await dialog.getByRole('button', { name: 'Add rate' }).click()
    await expect(dialog.getByRole('alert')).toContainText('Check the gross rate')
    await dialog.getByRole('checkbox').click()
    await page.getByRole('dialog').getByRole('button', { name: 'Add rate' }).click()
    await expect(page.getByText('The interest rate is saved.')).toBeVisible()
    await expect(page.getByText('Interest so far this year')).toBeVisible()
    await expect(page.getByText('Expected for the whole year')).toBeVisible()
    await expectAccessible(page)

    const history = page.getByRole('listitem').filter({ hasText: '2%' })
    await history.getByRole('button', { name: /^Change / }).click()
    const edit = page.getByRole('dialog', { name: 'Change interest rate' })
    await edit.getByLabel(/Interest rate/).fill('3')
    await edit.getByRole('button', { name: 'Save' }).click()
    await expect(page.getByText('3%', { exact: true })).toBeVisible()

    // Delete the entered rate through the confirmation dialog.
    await page
      .getByRole('listitem')
      .getByRole('button', { name: /^Delete / })
      .click()
    await page.getByRole('alertdialog').getByRole('button', { name: 'Delete rate' }).click()
    await expect(page.getByText('The interest rate is deleted.')).toBeVisible()

    // Enter a rate manually.
    await page.getByRole('button', { name: 'Add rate' }).click()
    const addDialog = page.getByRole('dialog', { name: 'Add interest rate' })
    await addDialog.getByLabel(/Interest rate/).fill('2.375')
    await addDialog.getByRole('button', { name: 'Add rate' }).click()
    await expect(page.getByText('2.375%').first()).toBeVisible()
  })

  test('shows the shared rate without editing buttons to a non-manager', async ({ page }) => {
    await page.goto(`/en-US/accounts/${sharedSavings}`)
    await expect(page.getByRole('heading', { level: 2, name: 'Interest' })).toBeVisible()
    await expect(page.getByText('2.5%').first()).toBeVisible()
    await expect(page.getByRole('button', { name: 'Add rate' })).toHaveCount(0)
    await expect(page.getByRole('listitem').getByRole('button', { name: /^Change / })).toHaveCount(0)
    await expect(page.getByRole('listitem').getByRole('button', { name: /^Delete / })).toHaveCount(0)
    await expectAccessible(page)
  })

  test('shows interest in forecast and goals in English at phone width', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 780 })

    await page.goto('/en-US/forecast')
    await page.getByText('How the monthly surplus works').click()
    await expect(page.getByText('Expected interest')).toBeVisible()
    await expect(page.getByText('Estimate before tax', { exact: true })).toBeVisible()
    await page.getByTitle('Show as table').click()
    await expect(page.getByRole('columnheader', { name: 'Interest' })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: 'Returning deposits' })).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)

    await page.goto('/en-US/goals')
    await page.locator('main button[data-ui-detail-trigger]').first().click()
    await expect(page.getByText('Expected interest before tax')).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
  })

  test('shows interest on accounts, forecast and goals in German at phone width', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 780 })
    await page.goto(`/de-DE/accounts/${savings}`)
    await expect(page.getByRole('heading', { level: 2, name: 'Zinsen' })).toBeVisible()
    await expect(page.getByText('Schätzung vor Steuern')).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)

    await page.goto('/de-DE/forecast')
    await page.getByText('So wird gerechnet').click()
    await expect(page.getByText('Erwartete Zinsen')).toBeVisible()
    await page.getByTitle('Als Tabelle zeigen').click()
    await expect(page.getByRole('columnheader', { name: 'Zinsen' })).toBeVisible()
    await expect(page.getByRole('columnheader', { name: 'Fälliges Festgeld' })).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)

    await page.goto('/de-DE/goals')
    await page.locator('main button[data-ui-detail-trigger]').first().click()
    await expect(page.getByText('Erwartete Zinsen vor Steuern')).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expectAccessible(page)
  })
})

test.describe('when a budget change fails', () => {
  test.use({ allowStatuses: [401, 500] })

  test('keeps the edited limit until the retry succeeds', async ({ context, page, request }) => {
    await signIn(context)
    await page.goto('/en-US/budgets')
    await page
      .getByRole('button', { name: /Details for .*Groceries/ })
      .first()
      .click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('button', { name: /Change .*Groceries/ }).click()
    const limit = dialog.getByLabel('Limit')
    await limit.fill('875')
    await page.route(
      '**/v1/budgets/*',
      (route) =>
        route.fulfill({
          status: 500,
          contentType: 'application/problem+json',
          headers: {
            'Access-Control-Allow-Origin': appOrigin,
            'Access-Control-Allow-Credentials': 'true',
          },
          json: { title: 'Failed', status: 500, code: 'internal' },
        }),
      { times: 1 },
    )
    const save = dialog.getByRole('button', { name: 'Save' })
    await save.click()
    await expect(dialog.getByRole('alert')).toBeVisible()
    await expect(limit).toHaveValue('875')
    await save.click()
    await expect(dialog).toHaveCount(0)
    expect(await sent(request)).toMatchObject({ amount: '875' })
  })
})
