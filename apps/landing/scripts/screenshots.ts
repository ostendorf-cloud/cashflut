// SPDX-License-Identifier: Elastic-2.0

// `task landing:screenshots`: takes the pictures of the landing page from the real web app.
//
// It starts the mock API and the static server of the browser tests of the app, opens the page
// Accounts in Chromium in both languages and both color modes, and writes PNG files into public/.
// The files are committed. Run it again when the web app changes its look. The static build of the
// app must exist: the task builds it first.
import { spawn } from 'node:child_process'
import { createServer, type AddressInfo } from 'node:net'
import { fileURLToPath } from 'node:url'
import { chromium, type Browser } from '@playwright/test'

const appDir = fileURLToPath(new URL('../../app', import.meta.url))
const outDir = fileURLToPath(new URL('../public', import.meta.url))

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer()
    server.on('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as AddressInfo
      server.close(() => resolve(port))
    })
  })
}

const apiPort = await freePort()
const appPort = await freePort()
const api = `http://127.0.0.1:${apiPort}`
const app = `http://127.0.0.1:${appPort}`

const servers = ['e2e/mock-api.ts', 'e2e/static-server.ts'].map((script) =>
  spawn(process.execPath, [script], {
    cwd: appDir,
    env: {
      ...process.env,
      E2E_API_PORT: String(apiPort),
      E2E_APP_PORT: String(appPort),
      E2E_APP_ORIGIN: app,
      E2E_API_URL: api,
    },
    stdio: ['ignore', 'ignore', 'inherit'],
  }),
)

async function ready(url: string) {
  for (let attempt = 0; attempt < 200; attempt++) {
    try {
      if ((await fetch(url)).ok) return
    } catch {
      // Not up yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`${url} does not answer`)
}

interface Picture {
  file: string
  locale: 'en-US' | 'de-DE'
  mode: 'light' | 'dark'
  width: number
  height: number
  /** The size of the page in CSS pixels is the size of the picture divided by this. */
  scale: number
}

async function take(browser: Browser, picture: Picture) {
  const { file, locale, mode, width, height, scale } = picture
  await fetch(`${api}/__mock/reset`, { method: 'POST' })
  if (locale === 'de-DE') await fetch(`${api}/__mock/german`, { method: 'POST' })
  const context = await browser.newContext({
    locale,
    colorScheme: mode,
    viewport: { width: width / scale, height: height / scale },
    deviceScaleFactor: scale,
    reducedMotion: 'reduce',
    // A service worker would answer requests past the route below.
    serviceWorkers: 'block',
  })
  await context.addCookies([{ name: 'mock_session', value: '1', url: api }])
  const page = await context.newPage()
  // The demo data has a bank whose consent has ended, which the tests of the app need. The pictures
  // show an installation in order, without that warning.
  await page.route(`${api}/v1/bank-connections*`, async (route) => {
    const response = await route.fetch()
    const body = (await response.json()) as { items: { state: string }[] }
    await route.fulfill({
      response,
      json: { ...body, items: body.items.filter((item) => item.state === 'active') },
    })
  })
  await page.goto(`${app}/${locale}`, { waitUntil: 'load' })
  await page.getByRole('main').getByRole('heading', { level: 2 }).first().waitFor()
  await page.evaluate(() => document.fonts.ready)
  await page.waitForTimeout(600)
  await page.screenshot({ path: `${outDir}/${file}` })
  await context.close()
  console.log(file)
}

try {
  await ready(`${api}/health`)
  await ready(`${app}/config.json`)
  const browser = await chromium.launch()
  try {
    for (const locale of ['en-US', 'de-DE'] as const) {
      for (const mode of ['light', 'dark'] as const) {
        await take(browser, {
          file: `app-${locale}-${mode}.png`,
          locale,
          mode,
          width: 1920,
          height: 1200,
          scale: 1.5,
        })
      }
      // The picture of a link preview.
      // A preview of 1200x630 pixels. The smaller scale fits the whole page into it, so nothing is cut.
      await take(browser, {
        file: `og-${locale}.png`,
        locale,
        mode: 'light',
        width: 1200,
        height: 630,
        scale: 5 / 6,
      })
    }
  } finally {
    await browser.close()
  }
} finally {
  for (const server of servers) server.kill()
}
