// SPDX-License-Identifier: Elastic-2.0

// Writes screenshots of the built web app against the mock API with the demo data of data.ts, to
// look at them. Run `task build:web` first, then in apps/app:
// `E2E_APP_PORT=<port> E2E_API_PORT=<port> node e2e/screenshot.ts <folder>`.
import { id } from './data.ts'
import { csrfValue } from './mock-accounts.ts'
import { spawn } from 'node:child_process'
import { mkdir } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { chromium, type Browser } from '@playwright/test'

const folder = process.argv[2]
const { E2E_APP_PORT: appPort, E2E_API_PORT: apiPort } = process.env
if (!folder || !appPort || !apiPort) {
  console.error('Usage: E2E_APP_PORT=<port> E2E_API_PORT=<port> node e2e/screenshot.ts <folder>')
  process.exit(2)
}
const app = `http://127.0.0.1:${appPort}`
const api = `http://127.0.0.1:${apiPort}`
process.env.E2E_APP_ORIGIN = app
process.env.E2E_API_URL = api

const servers = ['mock-api.ts', 'static-server.ts'].map((file) =>
  spawn(process.execPath, [fileURLToPath(new URL(file, import.meta.url))], {
    stdio: ['ignore', 'ignore', 'inherit'],
  }),
)

async function ready(url: string) {
  for (let attempt = 0; attempt < 200; attempt++) {
    try {
      if ((await fetch(url)).ok) return
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
  }
  throw new Error(`${url} does not answer`)
}

const shots = [
  ...['general', 'ai', 'data'].flatMap((tab) =>
    [360, 1280].map((width) => ({
      name: 'settings-' + tab + '-' + width,
      max: 5000,
      locale: 'en-US',
      mode: 'light' as const,
      path: '/settings?tab=' + tab,
      width,
    })),
  ),
  { name: 'accounts-en-light', max: 2000, locale: 'en-US', mode: 'light', path: '', width: 1280 },
  {
    name: 'account-de-dark',
    max: 900,
    locale: 'de-DE',
    mode: 'dark',
    path: '/accounts/01970000-0000-7000-8000-000000000103',
    width: 1280,
  },
  ...(['light', 'dark'] as const).flatMap((mode) =>
    [1280, 390].flatMap((width) =>
      ['connections', 'connection-open'].map((name) => ({
        name: `${name}-${width}-${mode}`,
        max: 1000,
        locale: 'de-DE',
        mode,
        path: '/connections',
        width,
      })),
    ),
  ),
  { name: 'household-en-light', max: 2000, locale: 'en-US', mode: 'light', path: '/household', width: 1280 },
] as const

// OVERVIEW_PICTURES=1 recreates the seven review views in a fresh workspace.
async function overviewPictures(browser: Browser, directory: string) {
  const paths = {
    overview: '',
    transactions: '/transactions',
    'transaction-open': '/transactions',
    categories: '/categories',
    'category-open': '/categories',
    account: '/account',
    'ai-operator': '/settings?tab=ai',
    'ai-settings': '/settings?tab=ai',
  }
  for (const colorScheme of ['light', 'dark'] as const) {
    const context = await browser.newContext({
      locale: 'en-US',
      colorScheme,
      reducedMotion: 'reduce',
      viewport: { width: 1440, height: 1000 },
    })
    await context.addCookies([{ name: 'cashflut_account', value: '1', url: api }])
    await context.route(/\/v1\/(me|accounts\/current\/profile)$/, async (route) => {
      const response = await route.fetch()
      await route.fulfill({
        response,
        json: { ...(await response.json()), name: 'Demo', display_name: 'Demo', email: 'demo@example.com' },
      })
    })
    await fetch(api + '/__mock/reset', { method: 'POST' })
    await fetch(api + '/__mock/overview-demo', { method: 'POST' })
    for (const [name, path] of Object.entries(paths)) {
      if (name === 'ai-operator') await fetch(api + '/__mock/operator-model', { method: 'POST' })
      if (name === 'ai-settings') await fetch(api + '/__mock/both-models', { method: 'POST' })
      const page = await context.newPage()
      if (path === '/transactions') {
        await page.route('**/v1/spaces/*/sorting*', async (route) => {
          const response = await route.fetch()
          await route.fulfill({ response, json: { ...(await response.json()), unsorted: 2 } })
        })
      }
      await page.goto(app + '/en-US' + path)
      await page.getByRole('main').getByRole('heading').first().waitFor()
      if (name === 'transaction-open') await page.getByRole('link', { name: 'Green Grocer' }).first().click()
      if (name === 'category-open')
        await page
          .getByRole('button', { name: /^Living/ })
          .first()
          .click()
      if (name.endsWith('-open')) await page.getByRole('dialog').waitFor()
      if (name === 'account') await page.getByRole('button', { name: /^Demo/ }).first().click()
      if (name === 'ai-operator') {
        await page.getByRole('heading', { name: 'Operator model' }).first().waitFor()
        await page.getByRole('button', { name: 'Connect a model' }).first().waitFor()
      }
      await page.mouse.move(0, 0)
      await page.waitForTimeout(600)
      for (const width of [1440, 1920, 2560, 360]) {
        await page.setViewportSize({ width, height: 1000 })
        await page.waitForTimeout(150)
        await page.screenshot({
          path: directory + '/' + name + '-' + width + '-' + colorScheme + '.png',
          animations: 'disabled',
        })
      }
      await page.close()
    }
    await context.close()
  }
}

async function reportPictures(browser: Browser, directory: string) {
  const widths = [1440, 360, 1920, 2560]
  const pages = ['statistics', 'net-worth', 'forecast', 'budgets', 'goals', 'household']
  await fetch(api + '/__mock/reset', { method: 'POST' })
  await fetch(api + '/__mock/report-demo', { method: 'POST' })
  for (const colorScheme of ['light', 'dark'] as const) {
    for (const width of widths) {
      const context = await browser.newContext({
        locale: 'de-DE',
        colorScheme,
        viewport: { width, height: 960 },
        reducedMotion: 'reduce',
      })
      await context.addCookies([{ name: 'cashflut_account', value: '1', url: api }])
      await context.route(/\/v1\/(me|accounts\/current\/profile)$/, async (route) => {
        const response = await route.fetch()
        await route.fulfill({
          response,
          json: { ...(await response.json()), name: 'Demo', display_name: 'Demo', email: 'demo@example.com' },
        })
      })
      await Promise.all(
        pages.map(async (name) => {
          const page = await context.newPage()
          const capture = async (state = '') => {
            await page.waitForTimeout(450)
            await page.screenshot({
              path: directory + '/' + name + state + '-' + width + '-' + colorScheme + '.png',
              fullPage: !state,
            })
          }
          await page.goto(app + '/de-DE/' + name)
          await page.locator('main h2').first().waitFor({ state: 'attached' })
          if (name === 'statistics') {
            const categories = page.locator('section[aria-labelledby="statistics-categories"]')
            for (const [label, icon, color] of [
              ['Lebensmittel', 'cart', 'orange'],
              ['Mobilität', 'bike', 'teal'],
              ['Freizeit', 'sun', 'amber'],
            ] as const) {
              const row = categories.getByRole('listitem').filter({ hasText: label }).first()
              await row
                .locator('[data-category-icon="' + icon + '"]')
                .first()
                .waitFor()
              await row
                .locator('rect[fill="var(--category-' + color + '-fill)"]')
                .waitFor({ state: 'attached' })
            }
            await categories.getByRole('button', { name: '2 weitere anzeigen' }).waitFor()
          }
          if (name === 'household') await page.locator('main dl').first().waitFor()
          if (['statistics', 'forecast', 'net-worth'].includes(name))
            await page.locator('main [role="img"] svg').first().waitFor()
          await page.evaluate(() => document.fonts.ready)
          await capture()
          if (name === 'budgets' || name === 'goals') {
            await page.locator('main button[data-ui-detail-trigger]').first().click()
            const panel = page.getByRole('dialog')
            await panel.waitFor()
            await capture('-panel')
            await panel.getByRole('button', { name: /Löschen/ }).click()
            await page.getByRole('alertdialog').waitFor()
            await capture('-confirm')
          }
          if (name === 'household') {
            await page.getByRole('button', { name: 'Person einladen', exact: true }).click()
            await capture('-invite')
            await page.keyboard.press('Escape')
            await page.locator('summary').filter({ hasText: 'Mehr' }).click()
            await page.getByRole('button', { name: 'Haushalt verlassen' }).click()
            await page.getByRole('alertdialog').waitFor()
            await capture('-confirm')
          }
          await page.close()
        }),
      )
      await context.close()
    }
  }
}

async function pagePictures(browser: Browser) {
  const change = async (action: string) => fetch(api + '/__mock/' + action, { method: 'POST' })
  for (const mode of ['light', 'dark'] as const)
    for (const width of [2560, 390]) {
      await change('reset')
      await change('portfolio-cash')
      await change('both-models')
      const context = await browser.newContext({
        colorScheme: mode,
        locale: 'en-US',
        reducedMotion: 'reduce',
        viewport: { width, height: width === 390 ? 844 : 1200 },
      })
      await context.addCookies([{ name: 'cashflut_account', value: '1', url: api }])
      const request = context.request
      const write = { headers: { 'X-CSRF-Token': csrfValue }, failOnStatusCode: true }
      const question = await request.post(api + '/v1/conversations', {
        ...write,
        data: { question: 'What did groceries cost?' },
      })
      const conversation = (await question.json()) as { id: string }
      const paths = [
        '',
        'account',
        'account/delete',
        'account/return',
        'account/verify',
        'accounts',
        'accounts/' + id(113),
        'budgets',
        'categories',
        'connections',
        'contracts',
        'forecast',
        'goals',
        'household',
        'import/' + id(101),
        'net-worth',
        'payments/' + id(400),
        'projects',
        'projects/' + id(800),
        'questions',
        'questions/' + conversation.id,
        'recipients/' + id(1000),
        'rules',
        'settings',
        'sign-in',
        'sorting',
        'statistics',
        'statistics/transactions?currency=EUR&figure=spending',
        'taxes',
        'transactions',
        'transactions/' + id(1000),
        'transactions/pending/' + id(2000),
      ]
      await request.patch(api + '/v1/accounts/' + id(113), { ...write, data: { kind: 'savings' } })
      for (const path of [...paths, 'transactions?booked']) {
        const page = await context.newPage()
        if (path === 'sign-in') await context.clearCookies()
        if (path === 'transactions?booked') await change('book-cinema')
        const name =
          path === 'transactions?booked'
            ? 'booked'
            : path
                .split('?')[0]!
                .replace(/\/01970000-.*/, '-detail')
                .replaceAll('/', '-') || 'overview'
        await page.goto(
          app +
            (path === 'account/return' ? '/' : '/en-US/') +
            (path === 'transactions?booked' ? 'transactions' : path),
        )
        await page.waitForLoadState('networkidle')
        if (path === 'accounts/' + id(113)) await page.reload({ waitUntil: 'networkidle' })
        const content = await page
          .locator('[data-page-content]')
          .boundingBox({ timeout: 150 })
          .catch(() => null)
        const search = await page
          .locator('input[type=search]')
          .first()
          .boundingBox({ timeout: 150 })
          .catch(() => null)
        console.log(
          name,
          width,
          mode,
          content?.width,
          search?.width,
          await page.evaluate(() => document.documentElement.scrollWidth),
        )
        await page.screenshot({ path: folder + '/' + name + '-' + width + '-' + mode + '.png' })
        await page.close()
        if (path === 'sign-in') await context.addCookies([{ name: 'cashflut_account', value: '1', url: api }])
      }
      await context.close()
    }
}

async function standardPictures(browser: Browser) {
  for (const shot of shots) {
    if (process.env.CONNECTION_PICTURES && !shot.name.startsWith('connection')) continue
    const context = await browser.newContext({
      locale: shot.locale,
      colorScheme: shot.mode,
      viewport: { width: shot.width, height: 800 },
      reducedMotion: 'reduce',
    })
    await context.addCookies([{ name: 'cashflut_account', value: '1', url: api }])
    const page = await context.newPage()
    if (shot.name.startsWith('connection')) {
      await fetch(`${api}/__mock/reset`, { method: 'POST' })
      await fetch(`${api}/__mock/accesses`, { method: 'POST' })
      await page.route('**/v1/me', async (route) => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...(await response.json()), name: 'Demo' } })
      })
    }
    await page.goto(`${app}/${shot.locale}${shot.path}`)
    await page.getByRole('main').getByRole('heading', { level: 2 }).first().waitFor()
    if (shot.name.startsWith('connection-open')) await page.getByRole('button', { name: 'Demo Bank' }).click()
    await page.waitForTimeout(600)
    // The viewport grows to the page, so that the sidebar reaches the bottom of the picture. A long
    // list of transactions is cut off.
    const full = await page.evaluate(() => document.documentElement.scrollHeight)
    await page.setViewportSize({ width: shot.width, height: Math.min(Math.max(full, 800), shot.max) })
    await page.screenshot({ path: `${folder}/${shot.name}.png` })
    await context.close()
  }
}

async function designPictures(browser: Browser, drafts: string) {
  for (const colorScheme of ['light', 'dark'] as const) {
    await fetch(api + '/__mock/reset', { method: 'POST' })
    const context = await browser.newContext({ colorScheme, reducedMotion: 'reduce', locale: 'de-DE' })
    await context.addCookies([
      { name: 'cashflut_account', value: '1', url: api },
      { name: 'cashflut_csrf', value: csrfValue, url: app },
    ])
    const page = await context.newPage()
    const capture = async (name: string) => {
      for (const width of [1440, 360, 390, 1920, 2560]) {
        await page.setViewportSize({ width, height: width < 400 ? 844 : 1100 })
        await page.waitForTimeout(180)
        await page.screenshot({
          path: folder + '/' + name + '-' + width + '-' + colorScheme + '.png',
          animations: 'disabled',
          fullPage: !(await page.locator('[role=dialog],[role=alertdialog]').count()),
        })
      }
    }
    for (const draft of [
      'recurring',
      'recurring-open',
      'household',
      'household-person',
      'household-shares',
      'settings',
      'ai-settings',
      'ai-settings-household',
    ]) {
      await page.goto('file://' + drafts + '/' + draft + '.html', { waitUntil: 'domcontentloaded' })
      await capture('draft-' + draft)
    }
    await fetch(api + '/__mock/contracts-picture', { method: 'POST' })
    for (const view of ['person', 'household']) {
      await page.goto(app + '/de-DE/contracts?view=' + view, { waitUntil: 'networkidle' })
      await capture('contracts-' + view)
      await page
        .getByRole('button', { name: view === 'person' ? 'Phone plan' : 'Home internet', exact: true })
        .click()
      await page.getByRole('dialog').waitFor()
      await capture('contracts-' + view + '-open')
    }
    const visit = async (path: string) => {
      await page.goto(app + '/de-DE/' + path, { waitUntil: 'networkidle' })
    }
    const button = (name: string | RegExp) =>
      page.getByRole('button', { name, exact: typeof name === 'string' })
    await fetch(api + '/__mock/reset', { method: 'POST' })
    await context.request.post(api + '/v1/households/' + id(11) + '/people', {
      headers: { 'X-CSRF-Token': csrfValue },
      data: { name: 'Mia' },
      failOnStatusCode: true,
    })
    await fetch(api + '/__mock/household-picture', { method: 'POST' })
    await page.route('**/comparison?*', async (route) => {
      const response = await route.fetch()
      const lines = await response.json()
      await route.fulfill({
        response,
        json: lines.map((line: object, i: number) => ({
          ...line,
          paid: ['950', '526.30', '0'][i],
          cost: ['885.78', '590.52', '0'][i],
          difference: ['64.22', '-64.22', '0'][i],
          shared_cost: '1476.30',
          balance: '0',
        })),
      })
    })
    await visit('household')
    await capture('household')
    for (const [name, label] of [
      ['member', /Sam.*sam@example/],
      ['person', /Mia.*Ohne/],
      ['invite', 'Person einladen'],
      ['individual', 'Anteile ändern'],
    ] as const) {
      await button(label).click()
      await page.getByRole('dialog').waitFor()
      if (name === 'individual') await button('Je Konto').click()
      await capture('household-' + name)
      if (name === 'person') {
        await button('Person entfernen').click()
        await capture('household-remove')
      }
      if (name === 'individual') {
        await button('Für alle Konten gleich').click()
        await capture('household-shares')
      }
      await page.keyboard.press('Escape')
    }
    for (const [name, label] of [
      ['rename', 'Haushalt umbenennen'],
      ['add', 'Person hinzufügen'],
      ['history', 'Verschickte Einladungen'],
      ['leave', 'Haushalt verlassen'],
    ] as const) {
      await button('Mehr').click()
      if (name === 'rename') await capture('household-menu')
      await page.getByRole('menuitem', { name: label }).click()
      await page.getByRole(name === 'leave' ? 'alertdialog' : 'dialog').waitFor()
      await capture('household-' + name)
      await page.keyboard.press('Escape')
    }
    await visit('accounts/' + id(103))
    await button('Anteile ändern').click()
    await page.getByRole('dialog').waitFor()
    await capture('account-shares')
    await page.route(
      '**/v1/households/*/shares',
      async (route) => {
        const body = route.request().postDataJSON()
        body.accounts[0].shares[0].percent = '70'
        body.accounts[0].shares[1].percent = '30'
        await route.fetch({ postData: body })
        await route.fulfill({
          status: 409,
          contentType: 'application/problem+json',
          json: { title: 'Conflict', code: 'shares_changed', status: 409 },
        })
      },
      { times: 1 },
    )
    await page.getByLabel('Anteil von Alex in Prozent').fill('55')
    await page.getByLabel('Anteil von Sam in Prozent').fill('45')
    await button('Anteile speichern').click()
    await button('Anteile geprüft').waitFor()
    await capture('shares-conflict')
    await visit('settings')
    await capture('settings')
    await page.getByText('Steuer auf Zinsen schätzen', { exact: true }).click()
    await capture('settings-tax')
    await fetch(api + '/__mock/operator-model', { method: 'POST' })
    await visit('settings?tab=ai')
    await capture('ai-settings')
    await button('Haushalt').click()
    await capture('ai-settings-disabled')
    await page.getByRole('switch', { name: 'Empfänger' }).click()
    await page
      .getByRole('dialog')
      .getByRole('button', { name: /bestätigen und einschalten/i })
      .click()
    await page
      .getByText(/Du hast zugestimmt/)
      .first()
      .waitFor()
    await fetch(api + '/__mock/member-approves', { method: 'POST' })
    await visit('settings?tab=ai&scope=household')
    await page.getByRole('slider').waitFor()
    await capture('ai-settings-household')
    await button('Modell verbinden').click()
    await page.getByRole('dialog').waitFor()
    await capture('ai-settings-setup')
    await fetch(api + '/__mock/own-models', { method: 'POST' })
    await visit('settings?tab=ai&scope=household')
    await capture('ai-settings-pending')
    await context.close()
  }
}
try {
  await ready(`${api}/health`)
  await ready(`${app}/config.json`)
  await mkdir(folder, { recursive: true })
  const browser = await chromium.launch()
  if (process.env.DESIGN_DRAFTS) await designPictures(browser, process.env.DESIGN_DRAFTS)
  else if (process.env.PAGE_PICTURES) await pagePictures(browser)
  else if (process.env.REPORT_PICTURES) await reportPictures(browser, folder)
  else if (process.env.OVERVIEW_PICTURES) await overviewPictures(browser, folder)
  else await standardPictures(browser)
  await browser.close()
} finally {
  for (const server of servers) server.kill()
}
