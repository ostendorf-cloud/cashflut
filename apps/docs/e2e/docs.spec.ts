// SPDX-License-Identifier: Elastic-2.0

import { expect, test, type Page } from '@playwright/test'

const site = process.env.DOCS_TEST_URL!
const base = new URL(site + '/').pathname
const first = 'getting-started/run-cashflut'
const english = {
  code: 'en-US',
  start: 'Run Cashflut',
  switch: 'Change language',
  target: 'Deutsch',
  section: 'Guides',
  title: 'Share an account in a household',
  navigation: 'Page navigation',
  previous: 'Connect a bank',
  next: 'Import a bank file',
}
const german = {
  code: 'de-DE',
  start: 'Cashflut starten',
  switch: 'Sprache wechseln',
  target: 'English',
  section: 'Anleitungen',
  title: 'Ein Konto im Haushalt teilen',
  navigation: 'Seitennavigation',
  previous: 'Eine Bank verbinden',
  next: 'Eine Bankdatei importieren',
}

for (const [locale, scripts, root] of [
  ['de-DE', false, english],
  ['de-DE', true, german],
  ['fr-FR', true, english],
] as const) {
  test.describe(`${locale} with scripts ${scripts}`, () => {
    test.use({ locale, javaScriptEnabled: scripts })
    for (const [path, language] of [
      ['', root],
      ['en-US/', english],
      ['de-DE/', german],
    ] as const) {
      test(`start at /${path}`, async ({ page }) => {
        const suffix = scripts && !path ? '?source=test#intro' : ''
        await page.goto('./' + path + suffix)
        await expect(page).toHaveURL(site + '/' + language.code + '/' + first + '/' + suffix)
        await expect(page.locator('h1')).toHaveText(language.start)
      })
    }
  })
}

// The static page shows both buttons before Vue has attached their handlers.
async function openGuide(page: Page, language: typeof english) {
  await openPage(page, language.code + '/guides/share-an-account/')
}

async function openPage(page: Page, path: string) {
  const response = await page.goto('./' + path)
  await page.waitForFunction(() => '__vue_app__' in document.querySelector('#__nuxt')!)
  return response!
}

async function alternates(page: Page, html?: string) {
  return page.evaluate((source) => {
    const doc = source === undefined ? document : new DOMParser().parseFromString(source, 'text/html')
    const links = doc.head.querySelectorAll<HTMLLinkElement>('link[rel="alternate"][hreflang]')
    return Array.from(links, (link) => [link.hreflang, link.getAttribute('href')]).sort()
  }, html)
}

function expectedAlternates(path: string) {
  const en = site + '/en-US/' + path
  const de = site + '/de-DE/' + path
  const links = [
    ['en', en],
    ['en-US', en],
    ['x-default', en],
  ]
  if (!path.startsWith('api/')) links.push(['de', de], ['de-DE', de])
  return links.sort()
}

for (const [locale, path] of [
  ['en-US', 'guides/connect-a-bank'],
  ['de-DE', 'api/account/getme'],
  ['de-DE', 'guides/share-an-account'],
] as const) {
  test(`hreflang links include the base path once on ${locale}/${path}`, async ({ page }) => {
    // The served links can still be present when Vue mounts. Unhead writes the title
    // and the alternate links together, even when the title text stays the same.
    await page.addInitScript(() => {
      const observer = new MutationObserver((changes) => {
        const app = document.querySelector('#__nuxt')
        if (!app || !('__vue_app__' in app)) return
        if (!changes.some((change) => change.target === document.querySelector('title'))) return
        observer.disconnect()
        document.documentElement.dataset.headUpdated = 'true'
      })
      observer.observe(document, { childList: true, subtree: true })
    })
    const response = await openPage(page, locale + '/' + path + '/')
    const expected = expectedAlternates(path)
    expect(await alternates(page, await response.text())).toEqual(expected)
    await expect(page.locator('html')).toHaveAttribute('data-head-updated', 'true')
    expect(await alternates(page)).toEqual(expected)
  })
}

test('hreflang links include the base path once after client navigation', async ({ page }) => {
  await openGuide(page, german)
  const original = await page.evaluateHandle(() => document)
  await page.getByRole('navigation', { name: german.navigation }).locator('a').first().click()
  await expect(page).toHaveURL(site + '/de-DE/guides/connect-a-bank')
  expect(await original.evaluate((doc) => doc === document)).toBe(true)
  await expect.poll(() => alternates(page)).toEqual(expectedAlternates('guides/connect-a-bank'))
})

async function checkGuide(page: Page, language: typeof english, initial = false) {
  const section = base + language.code + '/guides/'
  const path = section + 'share-an-account'
  await expect(page).toHaveURL(new URL(path + (initial ? '/' : ''), site).href)
  await expect(page.locator('h1')).toHaveText(language.title)
  const sidebar = page.locator('[data-duxt-sidebar]')
  const current = sidebar.locator('a[aria-current="page"]')
  await expect(current).toHaveText(language.title)
  await expect(current).toHaveAttribute('href', path)
  await expect(sidebar.locator('[data-duxt-sidebar-group="/guides"]')).toContainText(language.section)
  const crumbs = page.locator('[data-slot="breadcrumb"]')
  await expect(crumbs.locator('a')).toHaveText(language.section)
  await expect(crumbs).toContainText(language.title)
  const links = page.getByRole('navigation', { name: language.navigation }).locator('a')
  await expect(links).toHaveCount(2)
  await expect(links.first()).toContainText(language.previous)
  await expect(links.first()).toHaveAttribute('href', section + 'connect-a-bank')
  await expect(links.last()).toContainText(language.next)
  await expect(links.last()).toHaveAttribute('href', section + 'import-a-file')
}

test('switch a guide repeatedly in one document', async ({ page }) => {
  await openGuide(page, english)
  await checkGuide(page, english, true)
  const document = await page.evaluateHandle(() => window.document)
  for (const [from, to] of [
    [english, german],
    [german, english],
    [english, german],
    [german, english],
  ] as const) {
    await page.getByRole('button', { name: from.switch }).click()
    const choices = page.getByRole('menuitem')
    await expect(choices).toHaveCount(2)
    const choice = choices.filter({ hasText: from.target })
    await expect(choice).toHaveAttribute('href', base + to.code + '/guides/share-an-account')
    await choice.click()
    await checkGuide(page, to)
    expect(await document.evaluate((original) => original === window.document)).toBe(true)
  }
  await page.getByRole('navigation', { name: english.navigation }).locator('a').last().click()
  await expect(page).toHaveURL(site + '/en-US/guides/import-a-file')
  await expect(page.locator('h1')).toHaveText(english.next)
})

for (const language of [english, german]) {
  test('search in ' + language.code, async ({ page }) => {
    await openGuide(page, language)
    await page
      .locator('[data-duxt-sidebar] button')
      .filter({ hasText: /Search|Suchen/ })
      .click()
    await page.getByRole('textbox').fill(language.start)
    await page.getByRole('option').filter({ hasText: language.start }).first().click()
    await expect(page).toHaveURL(site + '/' + language.code + '/' + first)
    await expect(page.locator('h1')).toHaveText(language.start)
  })
}
