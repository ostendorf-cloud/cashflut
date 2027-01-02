// SPDX-License-Identifier: Elastic-2.0

import { checkCopy } from '../../app/scripts/i18n-check-lib.ts'
import AxeBuilder from '@axe-core/playwright'
import { expect, test as base, type Page } from '@playwright/test'
import { browserStorage, privacySections, type LegalLocale } from '../app/legal/text.ts'

const bare = `http://127.0.0.1:${process.env.E2E_LANDING_BARE_PORT}`
const plain = `http://127.0.0.1:${process.env.E2E_LANDING_PLAIN_PORT}`

const deployments = {
  localized: process.env.E2E_LANDING_ORIGIN!,
  legacy: `http://127.0.0.1:${process.env.E2E_LANDING_LEGACY_PORT}`,
  name: `http://127.0.0.1:${process.env.E2E_LANDING_NAME_PORT}`,
  country: `http://127.0.0.1:${process.env.E2E_LANDING_COUNTRY_PORT}`,
  bare,
  plain,
}

// Every test fails on a console error, a page error, a policy violation or a request to another
// origin. A violation of the policy is a console error in Chromium.
const test = base.extend({
  page: async ({ page, baseURL }, use) => {
    const problems: string[] = []
    page.on('console', (message) => {
      if (message.type() !== 'error' && !/hydration/i.test(message.text())) return
      // An unknown address is meant to answer 404. Chromium reports that, and Nuxt reports that the
      // prerendered page holds the error it shows (NUXT_E1005).
      const expected = page.url().includes('/nowhere') && /404|NUXT_E1005/.test(message.text())
      if (!expected) problems.push(message.text())
    })
    page.on('pageerror', (error) => problems.push(error.message))
    page.on('request', (request) => {
      const url = new URL(request.url())
      // The servers without an operator and without the features are the same build on other ports.
      const own = [new URL(baseURL!).origin, ...Object.values(deployments)]
      if (url.protocol !== 'data:' && !own.includes(url.origin)) {
        problems.push(`request to another origin: ${url.href}`)
      }
    })
    await use(page)
    expect(problems).toEqual([])
  },
})

async function expectAccessible(page: Page) {
  for (const mode of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme: mode, reducedMotion: 'reduce' })
    await expect(page.locator('html')).toHaveClass(mode === 'dark' ? /dark/ : /^((?!dark).)*$/)
    await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
    const result = await new AxeBuilder({ page })
      .withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa'])
      .analyze()
    expect(result.violations, `axe findings in ${mode} mode`).toEqual([])
  }
}

async function expectNoSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  )
  expect(overflow).toBeLessThanOrEqual(0)
}

const sizes = [
  { width: 1440, height: 900 },
  { width: 360, height: 800 },
]

const languages = [
  {
    locale: 'en-US',
    composeNote: 'Try Compose on your own machine. It uses stubs for sign-in and banking.',
    heading: 'The accounts of your household, on your own server',
    screenshot: 'The overview in Cashflut with the amount left until the end of the month and example data',
    imprint: 'Imprint',
    disputes: 'dispute resolution proceedings',
    privacy: 'Privacy',
    cloudflareContract:
      /data processing agreement.*EU-US Data Privacy Framework.*standard contractual clauses/,
    missing: 'No details about the operator are set for this website.',
    docs: 'Read the documentation',
    license: 'Source available under the Elastic License 2.0',
    missingPage: 'Page not found',
    copies: 'Copies at Hetzner',
    copiesText: [
      'remain stored in the backups for up to 30 days',
      'copies of these files: receipts of tax marks and documents of contracts.',
      'its copy can remain stored for up to 40 days',
      'Each copy is locked for 50 days',
    ],
  },
  {
    locale: 'de-DE',
    composeNote:
      'Probiere Compose auf deinem Rechner aus. Dabei ersetzen Attrappen die Anmeldung und die Bank.',
    heading: 'Die Konten deines Haushalts, auf deinem eigenen Server',
    screenshot: 'Die Übersicht in Cashflut mit dem Betrag, der bis zum Monatsende bleibt, und Beispieldaten',
    imprint: 'Impressum',
    disputes: 'Streitbeilegungsverfahren',
    privacy: 'Datenschutz',
    cloudflareContract:
      /Vertrag über Auftragsverarbeitung.*EU-US Data Privacy Framework.*Standardvertragsklauseln/,
    missing: 'Für diese Website sind keine Angaben zum Betreiber hinterlegt.',
    docs: 'Dokumentation lesen',
    license: 'Quellcode verfügbar unter der Elastic License 2.0',
    missingPage: 'Seite nicht gefunden',
    copies: 'Kopien bei Hetzner',
    copiesText: [
      'in den Sicherungen noch bis zu 30 Tage gespeichert',
      'Kopien: Belege zu Steuermarkierungen und Dokumente zu Verträgen.',
      'ihre Kopie noch bis zu 40 Tage gespeichert',
      'ab dem Kopieren für 50 Tage gesperrt',
    ],
  },
]

async function expectVersion(page: Page, locale: string, repository = true) {
  const name = locale === 'de-DE' ? 'Rechtliches' : 'Legal'
  const row = page.getByRole('navigation', { name, exact: true })
  const value = process.env.VERSION?.trim() || 'dev'
  const release = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)
  const visible = row.getByText(release ? `v${value}` : value, { exact: true }).filter({ visible: true })
  await expect(visible).toBeVisible()
  const link = row.getByRole('link').filter({ hasText: value })
  if (release && repository) {
    await expect(link).toHaveAttribute(
      'href',
      `https://github.com/ostendorf-cloud/cashflut/releases/tag/v${value}`,
    )
    await expect(link).toHaveAccessibleName(
      `${locale === 'de-DE' ? 'Änderungen in' : 'Release notes for'} Cashflut ${value}`,
    )
  } else {
    await expect(link).toHaveCount(0)
  }
}

async function expectCopy(page: Page) {
  const messages = {
    title: await page.title(),
    body: await page.locator('body').innerText(),
    previews: await page
      .locator('meta[name="description"],meta[property^="og:"],meta[name^="twitter:"]')
      .evaluateAll((elements) => elements.map((element) => element.getAttribute('content')).join('\n')),
  }
  expect(checkCopy({ name: page.url(), messages }, 'landing')).toEqual([])
  expect(Object.values(messages).join('\n')).not.toContain('{product}')
  expect(messages.title).toContain('Cashflut')
}

test('spells the name on the language selector before the redirect', async ({ browser, baseURL }) => {
  const page = await browser.newPage({ javaScriptEnabled: false })
  await page.goto(baseURL + '/')
  await expectCopy(page)
  await page.close()
})

async function expectWays(page: Page, locale: string, note: string, configured: boolean) {
  const panel = page.getByRole('tabpanel')
  for (const engine of ['Docker', 'Podman', 'Helm']) {
    const tab = page.getByRole('tab', { name: engine })
    if (engine !== 'Docker') await tab.click()
    await expect(tab).toHaveAttribute('aria-selected', 'true')
    if (engine === 'Helm') {
      await expect(panel.locator('code')).toHaveJSProperty(
        'textContent',
        [
          'helm install cashflut oci://ghcr.io/ostendorf-cloud/charts/cashflut --version <version> \\',
          '  --namespace cashflut --values values.yaml --wait',
        ].join('\n'),
      )
    } else {
      await expect(panel.locator('code')).toHaveCount(0)
      await expect(panel).toContainText(note)
    }
    const link = panel.getByRole('link')
    if (configured) {
      const guide = engine === 'Helm' ? 'install-with-helm' : 'run-cashflut'
      await expect(link).toHaveAttribute(
        'href',
        `https://docs.example.com/${locale}/getting-started/${guide}/`,
      )
    } else {
      await expect(link).toHaveCount(0)
    }
    await expectCopy(page)
  }
}

for (const language of languages) {
  const { locale } = language
  test.describe(locale, () => {
    test('has one heading, the head and links that follow the settings', async ({ page, baseURL }) => {
      await page.goto(`/${locale}/`)
      await expect(page.locator('html')).toHaveAttribute('lang', locale)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(language.heading)
      await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', `${baseURL}/${locale}/`)
      await expect(page.locator('link[rel="alternate"][hreflang="x-default"]')).toHaveAttribute(
        'href',
        `${baseURL}/en-US/`,
      )
      await expect(page.locator('meta[property="og:image"]')).toHaveAttribute(
        'content',
        `${baseURL}/og-${locale}.png`,
      )
      await expect(page.getByRole('link', { name: language.docs })).toHaveAttribute(
        'href',
        `https://docs.example.com/${locale}/`,
      )
      await expectWays(page, locale, language.composeNote, true)
      await expect(page.locator('meta[property="og:site_name"]')).toHaveAttribute('content', 'Cashflut')
      for (const property of ['og:title', 'og:description', 'og:image:alt']) {
        await expect(page.locator(`meta[property="${property}"]`)).toHaveAttribute('content', /Cashflut/)
      }
      const data = await page.locator('script[type="application/ld+json"]').textContent()
      expect(data).not.toContain('{product}')
      expect(JSON.parse(data ?? '')['@graph']).toMatchObject([{ name: 'Cashflut' }, { name: 'Cashflut' }])
      await expect(page.getByRole('link', { name: language.license })).toHaveAttribute(
        'href',
        'https://git.example.com/cashflut/blob/main/LICENSE',
      )
      await expect(page.locator('a[href="https://app.example.com"]')).toBeVisible()
      await expectVersion(page, locale)
      const footer = page.getByRole('contentinfo')
      await expect(footer.getByRole('link', { name: language.imprint })).toHaveAttribute(
        'href',
        'https://example.com/imprint',
      )
      await expect(footer.getByRole('link', { name: language.privacy })).toHaveAttribute(
        'href',
        'https://example.com/privacy',
      )
    })

    test('shows the screenshot of its language and color mode', async ({ page }) => {
      await page.goto(`/${locale}/`)
      for (const mode of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme: mode })
        await expect(page.locator('meta[name="theme-color"]')).toHaveAttribute(
          'content',
          mode === 'dark' ? '#88d1a2' : '#296944',
        )
        const shot = page.locator(`img[src$="app-${locale}-${mode}.png"]`)
        await shot.scrollIntoViewIfNeeded()
        await expect(shot).toBeVisible()
        await expect(shot).toHaveAttribute('alt', language.screenshot)
        await expect.poll(() => shot.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(1920)
      }
    })

    for (const size of sizes) {
      test(`has no finding of axe and no sideways scrolling at ${size.width} pixels`, async ({ page }) => {
        await page.setViewportSize(size)
        for (const path of ['', 'imprint/', 'privacy/']) {
          await page.goto(`/${locale}/${path}`)
          await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
          await expectNoSidewaysScroll(page)
          await expectAccessible(page)
        }
      })
    }

    test('shows the operator on the legal pages', async ({ page }) => {
      for (const path of ['imprint', 'privacy']) {
        await page.goto(`/${locale}/${path}/`)
        await expectCopy(page)
        await expect(page.getByRole('main')).toContainText('Erika Beispiel')
        await expect(page.getByRole('main')).not.toContainText(language.missing)
      }
    })

    test('shows the note on consumer dispute resolution in the imprint', async ({ page }) => {
      await page.goto(`/${locale}/imprint/`)
      await expect(page.getByRole('main')).toContainText(language.disputes)
    })

    test('names the copies at Hetzner with their days', async ({ page }) => {
      await page.goto(`/${locale}/privacy/`)
      const copies = page.locator('#copies-at-hetzner')
      await expect(copies).toHaveCount(1)
      await expect(copies.getByRole('heading', { level: 2 })).toHaveText(language.copies)
      for (const text of language.copiesText) await expect(copies).toContainText(text)
    })

    test('shows the Cloudflare contract and transfer basis only when enabled', async ({ page }) => {
      const cloudflare = page.locator('#cloudflare')
      await page.goto(`/${locale}/privacy/`)
      await expect(cloudflare.locator('p').filter({ hasText: language.cloudflareContract })).toBeVisible()

      await page.goto(`${plain}/${locale}/privacy/`)
      await page
        .getByRole('banner')
        .getByRole('button', { name: /English|Deutsch/ })
        .click()
      await expect(page.getByRole('menuitemradio', { name: 'Deutsch' })).toBeVisible()
      await expect(cloudflare).toHaveCount(0)
    })

    test('describes the web app with what the installation switches on', async ({ page }) => {
      const code = locale as LegalLocale
      const sections = privacySections[code]
      const storage = page.locator('#local-storage')
      const provider = page.locator('#model [data-model-provider]')
      await page.goto(`/${locale}/privacy/`)
      for (const section of sections) {
        const element = page.locator(`section#${section.id}`)
        await expect(element.getByRole('heading', { level: 2 })).toHaveText(section.title)
        await expect(element.locator('p:not([data-model-provider])')).toHaveText([...section.paragraphs])
      }
      await expect(provider).toContainText('Example Model Provider.')
      await expect(storage).toContainText(browserStorage[code].app)
      await expect(storage).toContainText(browserStorage[code].docs)
      await expect(storage).toContainText(browserStorage[code].push)

      await page.goto(`${plain}/${locale}/privacy/`)
      // The language menu works only after the hydration, which must not bring a section back.
      await page
        .getByRole('banner')
        .getByRole('button', { name: /English|Deutsch/ })
        .click()
      await expect(page.getByRole('menuitemradio', { name: 'Deutsch' })).toBeVisible()
      for (const section of sections) {
        await expect(page.locator(`section#${section.id}`)).toHaveCount(section.feature ? 0 : 1)
      }
      await expect(storage).toContainText(browserStorage[code].app)
      await expect(storage).toContainText(browserStorage[code].docs)
      await expect(provider).toHaveCount(0)
      await expect(page.locator('#model')).toContainText(
        code === 'de-DE' ? 'Bei einem eigenen Modell' : 'If you use your own model',
      )
      await expect(storage).not.toContainText('cashflut-push-subscription')
    })

    test('shows the title and one sentence without an operator', async ({ page }) => {
      for (const [path, title] of [
        ['imprint', language.imprint],
        ['privacy', language.privacy],
      ] as const) {
        await page.goto(`${bare}/${locale}/${path}/`)
        await expectCopy(page)
        await expect(page.getByRole('heading', { level: 1 })).toHaveText(title)
        await expect(page.getByRole('main')).toContainText(language.missing)
        await expect(page.getByRole('main').getByRole('heading')).toHaveCount(1)
      }
    })

    test('has no link and no clone command without the addresses, and hydrates', async ({ page }) => {
      await page.goto(`${bare}/${locale}/`)
      await expectVersion(page, locale, false)
      const footer = page.getByRole('contentinfo')
      await expect(footer.getByRole('link', { name: language.imprint })).toHaveCount(0)
      await expect(footer.getByRole('link', { name: language.privacy })).toHaveCount(0)
      await expect(page.getByRole('link', { name: language.docs })).toHaveCount(0)
      await expect(page.getByRole('link', { name: language.license })).toHaveCount(0)
      await expect(page.locator('a[href*="example.com"], a[href*="__ss_"]')).toHaveCount(0)
      await expectWays(page, locale, language.composeNote, false)
    })

    test('answers an unknown address with its own page', async ({ page }) => {
      const response = await page.goto(`/${locale}/nowhere`)
      expect(response?.status()).toBe(404)
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(language.missingPage)
      await expect(page.getByRole('banner')).toBeVisible()
    })
  })
}

for (const path of ['/', '/imprint', '/privacy']) {
  const target = path === '/' ? '/' : `${path}/`

  test(`leads ${path} to the language of the browser, else to English`, async ({ browser }) => {
    for (const [locale, expected] of [
      ['de-DE', 'de-DE'],
      ['fr-FR', 'en-US'],
    ] as const) {
      const context = await browser.newContext({ locale })
      const page = await context.newPage()
      await page.goto(`${process.env.E2E_LANDING_ORIGIN}${path}`)
      await expect(page).toHaveURL(new RegExp(`/${expected}${target}$`))
      expect(await context.cookies()).toEqual([])
      await context.close()
    }
  })

  test(`leads ${path} to the stored language`, async ({ page, context }) => {
    await page.goto('/en-US/')
    await page.getByRole('button', { name: 'Language: English' }).click()
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(/\/de-DE\/$/)
    await page.goto(path)
    await expect(page).toHaveURL(new RegExp(`/de-DE${target}$`))
    expect(await context.cookies()).toEqual([])
  })
}

async function expectProvider(page: Page, mode: string, locale: string) {
  const main = page.locator('main')
  await expect(main).not.toContainText('__ss_')
  if (['plain', 'bare', 'country'].includes(mode)) {
    await expect(page.locator('#model')).toHaveCount(mode === 'bare' ? 0 : 1)
    await expect(page.locator('#model [data-model-provider]')).toHaveCount(0)
    await expect(main).not.toContainText(
      /Example Model Provider|Germany or Finland|Deutschland oder Finnland/,
    )
    return
  }
  const german = locale === 'de-DE'
  await expect(page.locator('#model')).toContainText(
    german ? 'gelten nur für das Modell des Betreibers' : 'apply only to the operator’s model',
  )
  const label = german ? 'Land' : 'Country'
  const country = german && mode === 'localized' ? 'Deutschland oder Finnland' : 'Germany or Finland'
  const prefix = german
    ? 'Anbieter des Modells und damit Empfänger dieser Daten:'
    : 'The provider of the model, and with that the recipient of this data:'
  const suffix = mode === 'name' ? '' : ` ${label}: ${country}.`
  await expect(page.locator('#model [data-model-provider]')).toHaveText(
    `${prefix} Example Model Provider.${suffix}`,
  )
}

for (const [mode, origin] of Object.entries(deployments)) {
  test.describe(`provider HTML with ${mode}`, () => {
    test.use({ javaScriptEnabled: false })
    test('serves both languages', async ({ page }) => {
      for (const { locale } of languages) {
        const response = await page.goto(`${origin}/${locale}/privacy/`)
        expect(response?.ok()).toBe(true)
        expect(await response!.text()).not.toContain('__ss_')
        await expectProvider(page, mode, locale)
      }
    })
  })

  test(`provider with ${mode} follows the keyboard language switch`, async ({ page }) => {
    await page.goto(`${origin}/en-US/privacy/`)
    await page.waitForFunction(() => '__vue_app__' in document.querySelector('#__nuxt')!)
    await page.getByRole('button', { name: 'Language: English' }).press('Enter')
    const german = page.getByRole('menuitemradio', { name: 'Deutsch' })
    await expect(german).toBeVisible()
    await expectProvider(page, mode, 'en-US')
    await german.press('Enter')
    await expect(page).toHaveURL(/\/de-DE\/privacy\/?$/)
    await expectProvider(page, mode, 'de-DE')
  })
}
