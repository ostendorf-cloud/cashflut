// SPDX-License-Identifier: Elastic-2.0

// Measures every page and every panel of layout-pages.ts with the layout rules of the shared UI.
import { fileURLToPath } from 'node:url'
import { checkLayout, checkLayoutCoverage } from '@ostendorf-cloud/ui/scripts/layout.mjs'
import type { Page } from '@playwright/test'
import { expect, signIn } from './fixtures'
import { test, watched } from './layout-fixtures'
import { entries as pages, type LayoutCase, type LayoutEntry } from './layout-pages'

const directory = fileURLToPath(new URL('../app/pages', import.meta.url))

/** The path of a page file, with its parameters as they are written in the name. */
const routeOf = (file: string) => '/' + file.replace(/\.vue$/, '').replace(/(^|\/)index$/, '')

/** Matches the addresses of a page file, with or without the language. */
function addressOf(file: string) {
  const path = routeOf(file)
    .replace(/\/$/, '')
    .replaceAll(/\[\w+\]/g, '[^/]+')
  return new RegExp(`^(/en-US)?${path}/?$`)
}

function checkInventory(entries: readonly LayoutEntry[]) {
  const faults: string[] = []
  const files = entries.map((entry) => entry.file)
  const names = entries.flatMap((entry) => ('cases' in entry ? entry.cases.map((item) => item.name) : []))
  for (const list of [files, names])
    for (const name of new Set(list.filter((value, index) => list.indexOf(value) !== index)))
      faults.push(`Duplicate ${name}`)
  for (const entry of entries)
    if ('cases' in entry && !entry.cases.length) faults.push(`No case for ${entry.file}`)
  const measured = entries.filter((entry) => 'cases' in entry).map((entry) => entry.file)
  try {
    checkLayoutCoverage(directory, measured.map(routeOf), {
      routes: Object.fromEntries(measured.map((file) => [file, routeOf(file)])),
      exceptions: Object.fromEntries(
        entries.flatMap((entry) => ('excluded' in entry ? [[entry.file, entry.excluded]] : [])),
      ),
    })
  } catch (error) {
    faults.push((error as Error).message)
  }
  if (faults.length) throw new Error(faults.join('\n'))
}

test('the list names every page file once', () => {
  const entries = [...pages]
  checkInventory(entries)
})

test('the list check names each kind of gap', () => {
  const [first, ...others] = pages
  const gaps = (entries: LayoutEntry[]) => () => checkInventory(entries)
  expect(gaps(others)).toThrow(first!.file)
  expect(gaps([...pages, first!])).toThrow(`Duplicate ${first!.file}`)
  expect(gaps([...pages, { file: 'gone.vue', excluded: 'It redirects.' }])).toThrow('gone.vue')
  expect(gaps([...others, { file: first!.file, cases: [] }])).toThrow(`No case for ${first!.file}`)
  expect(gaps([...others, { file: first!.file, excluded: ' ' }])).toThrow(first!.file)
  expect(gaps([])).toThrow(first!.file)
})

/** The content of a case, in the topmost overlay when the steps open one. */
const contentOf = (page: Page, { shows, overlay }: Pick<LayoutCase, 'shows' | 'overlay'>) =>
  shows(overlay ? page.getByRole(overlay).last() : page)

test('a panel does not count content of the page behind it', async ({ page }) => {
  const shows: LayoutCase['shows'] = (scope) => scope.getByText('Two tickets')
  await page.setContent('<p>Two tickets</p><div role="dialog">Loading</div>')
  await expect(contentOf(page, { shows })).toHaveCount(1)
  await expect(contentOf(page, { shows, overlay: 'dialog' })).toHaveCount(0)
})

/** Nothing loads or moves any more, and what the steps opened is still open. */
async function settle(page: Page, state: LayoutCase) {
  await expect(contentOf(page, state)).toBeVisible()
  await expect(page.locator('[data-slot=skeleton]').filter({ visible: true })).toHaveCount(0)
  // A message of a step covers the content for a few seconds.
  await expect(page.locator('[data-sonner-toast]')).toHaveCount(0, { timeout: 10_000 })
  // The skip link and the links of the cards show only on focus or below the pointer.
  await page.mouse.move(0, 0)
  await page.evaluate(() => window.scrollTo(0, 0))
  await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running'))
}

test.describe('layout', () => {
  test.use({ allowStatuses: [401, 403] })
  for (const entry of pages) {
    if (!('cases' in entry)) continue
    for (const state of entry.cases) {
      test(state.name, async ({ page, context, request, servers }, info) => {
        if (!state.signedOut) await signIn(context, servers.app)
        for (const action of state.mock ?? []) {
          expect((await request.post(`${servers.api}/__mock/${action}`)).ok()).toBe(true)
        }
        const watch = watched(page, info, () => settle(page, state), !state.overlay)
        if (state.prepare) await watch.kept(() => state.prepare!(page))
        await checkLayout(watch.page, [state.url], () =>
          watch.kept(async () => {
            for (const step of state.steps ?? []) {
              if (typeof step === 'function') await step(page)
              else await page.getByRole('button', { name: step, exact: true }).first().click()
            }
            const path = () => new URL(page.url()).pathname
            await expect.poll(path).toMatch(addressOf(entry.file))
            const expected = state.lands ?? new URL(state.url, servers.app).pathname
            if (typeof expected === 'string') await expect.poll(path).toBe(expected)
            else await expect.poll(path).toMatch(expected)
          }),
        )
        // Both themes at every width.
        expect(watch.measured()).toBe(8)
      })
    }
  }
})
