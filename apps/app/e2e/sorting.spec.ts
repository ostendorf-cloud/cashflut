// SPDX-License-Identifier: Elastic-2.0

import { expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures'
import { personalSpace, categoryId, seed } from './data'

for (const locale of ['en-US', 'de-DE'] as const) {
  test.describe(locale, () => {
    const de = locale === 'de-DE'
    test.use({ hasTouch: de, viewport: { width: 360, height: 800 } })
    test('distinguishes top-level category drafts', async ({ page, context }) => {
      await signIn(context)
      await page.route('**/v1/spaces/*/sorting**', (route) =>
        route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: '2026-01-02T00:00:00Z',
            unsorted: 0,
            suggested: 2,
            recent: 0,
            proposals: 2,
            items: [],
            groups: ['income', 'spending'].map((category_kind, i) => ({
              id: categoryId(personalSpace.id, i + 4),
              kind: 'category',
              category_kind,
              label: 'Archery',
              count: 1,
              version: 'a'.repeat(64),
            })),
          },
        }),
      )
      await page.goto('/' + locale + '/sorting?section=proposals')
      await expect(page.getByText(de ? 'Einnahme · Oberste Ebene' : 'Income · Top level')).toBeVisible()
      await expect(page.getByText(de ? 'Ausgabe · Oberste Ebene' : 'Spending · Top level')).toBeVisible()
    })
    test('returns to proposals after saving a rule from detail', async ({ page, context }) => {
      await signIn(context)
      const id = categoryId(personalSpace.id, 4)
      const rule = {
        category_id: categoryId(personalSpace.id, 3),
        priority: 100,
        counterparty: 'Shop',
        direction: 'cost',
      }
      const version = 'a'.repeat(64)
      let pending = true
      await page.route('**/v1/category-rules/preview', (route) =>
        route.fulfill({ json: { matched: 2, changed: 2, items: [], version } }),
      )
      await page.route('**/v1/spaces/*/sorting**', (route) => {
        const req = route.request()
        if (req.method() === 'POST') {
          const body = req.postDataJSON()
          if (
            body.id === id &&
            body.action === 'approve' &&
            body.preview_version === version &&
            body.rule.counterparty === 'Shop' &&
            body.rule.direction === 'cost'
          )
            pending = false
          return route.fulfill({ status: 204 })
        }
        const params = new URL(req.url()).searchParams
        if (params.has('reference') && (!pending || params.get('reference') !== id))
          return route.fulfill({ status: 404 })
        return route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: '2026-01-02T00:00:00Z',
            unsorted: 0,
            suggested: 0,
            recent: 0,
            proposals: pending ? 1 : 0,
            items: [],
            groups:
              pending && params.get('section') === 'proposals'
                ? [{ id, kind: 'rule', label: 'Shop', rule, count: 2, version }]
                : [],
          },
        })
      })
      await page.goto('/' + locale + '/sorting?section=proposals&reference=' + id)
      await page.getByRole('button', { name: de ? 'Vorschau zeigen' : 'Show preview' }).click()
      const dialog = page.getByRole('dialog')
      await expect(dialog.getByRole('button', { name: de ? 'Ausgaben' : 'Expenses' })).toHaveAttribute(
        'aria-pressed',
        'true',
      )
      await expect(dialog.getByRole('status')).toContainText(de ? '2 ändern sich' : '2 change')
      await dialog.getByRole('button', { name: de ? 'Speichern' : 'Save' }).click()
      await expect.poll(() => pending).toBe(false)
      await expect(page).not.toHaveURL(/reference=/)
      await expect(page).toHaveURL(/section=proposals/)
      await expect(page.getByText(de ? 'Keine Einträge' : 'Nothing here')).toBeVisible()
    })
    test('review automatic sorting', async ({ page, context }) => {
      await signIn(context)
      const run = categoryId(personalSpace.id, 3)
      const item = {
        ...seed(Date.now()).transactions[0]!,
        category_source: 'ai',
        category_id: categoryId(personalSpace.id, 3),
        ai_score: 95,
        ai_run_id: run,
      }
      const nextRun = categoryId(personalSpace.id, 5)
      const second = {
        ...item,
        own_transfer: true,
        amount: '123.45',
        id: categoryId(personalSpace.id, 6),
        ai_run_id: nextRun,
      }
      const third = { ...second, amount: '-678.90', id: categoryId(personalSpace.id, 7) }
      let corrected = false
      let single = true
      let active = true
      let acknowledged = false
      let through = '2026-01-02T00:00:00Z'
      await page.route('**/v1/spaces/*/sorting**', async (route) => {
        const req = route.request()
        if (req.method() === 'POST') {
          const body = req.postDataJSON()
          if (body.action === 'acknowledge') acknowledged = true
          if (body.run_id === nextRun && body.transaction_id === second.id) single = false
          else if (body.run_id === nextRun && !body.transaction_id && body.version === 'a'.repeat(64))
            active = false
          return route.fulfill({ status: 204 })
        }
        const params = new URL(req.url()).searchParams
        const later = (params.get('through') ?? through) === '2026-01-03T00:00:00Z'
        const rows = later ? (active ? (single ? [second, third] : [third]) : []) : corrected ? [] : [item]
        const id = later ? nextRun : run
        const reference = params.get('reference')
        if (reference && (reference !== id || !rows.length)) return route.fulfill({ status: 404 })
        const section = params.get('section')
        return route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: params.get('through') ?? through,
            unsorted: 0,
            suggested: 0,
            proposals: 0,
            recent: rows.length,
            items: reference && params.has('through') && params.has('since') ? rows : [],
            groups:
              rows.length && section === 'recent'
                ? [
                    {
                      id,
                      label: '',
                      applied_at: later ? '2026-01-02T12:00:00Z' : '2026-01-01T00:00:00Z',
                      count: rows.length,
                      version: 'a'.repeat(64),
                    },
                  ]
                : [],
          },
        })
      })
      await page.goto('/' + locale + '/sorting?section=recent')
      const undo = page.getByRole('button', {
        name: de ? 'Durchlauf rückgängig machen' : 'Undo run',
        exact: true,
      })
      await expect(undo).toBeVisible()
      await expect.poll(() => acknowledged).toBe(true)
      await page.getByRole('button', { name: de ? 'Umsätze anzeigen' : 'Show payments' }).click()
      await expect(page).toHaveURL(/reference=/)
      await page.reload()
      const origin = page.getByText(
        de ? 'Automatisch vom Modell zugeordnet. 95' : 'Applied automatically by the model. 95',
      )
      await expect(origin).toBeVisible()
      await page.goBack()
      await expect(page).toHaveURL(/through=/)
      await page.getByRole('button', { name: de ? 'Umsätze anzeigen' : 'Show payments' }).click()
      await expect(origin).toBeVisible()
      await page.getByRole('button', { name: de ? 'Kategorie ändern' : 'Change category' }).click()
      await expect(page.getByRole('dialog')).toContainText(
        de ? 'Automatisch vom Modell zugeordnet.' : 'Applied automatically by the model.',
      )
      await page.route('**/v1/transactions/*/category', (route) => {
        corrected = route.request().postDataJSON().category_id === null
        return route.fulfill({
          json: { ...item, category_source: 'manual', category_id: null, ai_run_id: null },
        })
      })
      await page.getByRole('dialog').getByRole('combobox').selectOption('')
      await page.getByRole('button', { name: de ? 'Kategorie speichern' : 'Save category' }).click()
      await expect.poll(() => corrected).toBe(true)
      await expect(page.getByRole('dialog')).toBeHidden()
      await expect(page).not.toHaveURL(/reference=/)
      await expect(page.getByText(de ? 'Keine Einträge' : 'Nothing here')).toBeVisible()
      await page.getByRole('button', { name: de ? /^Unsortiert/ : /^Unsorted/ }).click()
      await expect(page).toHaveURL(/section=unsorted/)
      through = '2026-01-03T00:00:00Z'
      await page.getByRole('button', { name: de ? /Seit dem letzten Besuch/ : /Since last visit/ }).click()
      await expect(page).toHaveURL(/through=2026-01-03/)
      await page.getByRole('button', { name: de ? 'Umsätze anzeigen' : 'Show payments' }).click()
      await expect(origin).toHaveCount(2)
      for (const colorScheme of ['light', 'dark'] as const) {
        await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' })
        await expect(page.locator('html')).toHaveClass(colorScheme === 'dark' ? /dark/ : /^((?!dark).)*$/)
        for (const amount of [/123[.,]45/, /678[.,]90/]) {
          const value = page.getByText(amount)
          await expect(value).toBeVisible()
          await expect(value).toHaveCSS(
            'color',
            await page.evaluate(() => getComputedStyle(document.body).color),
          )
        }
      }
      await page
        .getByRole('button', { name: de ? 'Rückgängig' : 'Undo', exact: true })
        .first()
        .click()
      await expect.poll(() => single).toBe(false)
      await expect(page).not.toHaveURL(/reference=/)
      await expect(page.getByRole('heading', { name: de ? /1 Umsatz$/ : /1 payment$/ })).toBeVisible()
      await expectAccessible(page)
      await page.evaluate(() => (document.documentElement.style.fontSize = '200%'))
      await expectNoSidewaysScroll(page)
      if (de) await undo.tap()
      else {
        await undo.focus()
        await page.keyboard.press('Enter')
      }
      const confirm = page
        .getByRole('alertdialog')
        .getByRole('button', { name: de ? 'Rückgängig' : 'Undo', exact: true })
      if (de) await confirm.tap()
      else {
        await confirm.focus()
        await page.keyboard.press('Enter')
      }
      await expect(undo).toBeHidden()
      await expect.poll(() => active).toBe(false)
    })
  })
}

test('reviews a proposal and refreshes the open payment badge', async ({ page, context }) => {
  await signIn(context)
  const proposal = categoryId(personalSpace.id, 4)
  let pending = true
  const through = '2026-01-02T00:00:00Z'
  await page.route('**/v1/spaces/*/sorting**', async (route) => {
    const req = route.request()
    if (req.method() === 'POST') {
      const body = req.postDataJSON()
      if (body.id === proposal && body.action === 'approve' && body.version === 'a'.repeat(64))
        pending = false
      return route.fulfill({ status: 204 })
    }
    const url = new URL(req.url())
    const active = pending && url.pathname.includes(personalSpace.id)
    const groups =
      active && url.searchParams.get('section') === 'proposals'
        ? [{ id: proposal, kind: 'category', label: 'Archery', count: 2, version: 'a'.repeat(64) }]
        : []
    return route.fulfill({
      json: {
        since: '1970-01-01T00:00:00Z',
        through,
        unsorted: 0,
        suggested: active ? 2 : 0,
        recent: 0,
        proposals: active ? 1 : 0,
        items: [],
        groups,
      },
    })
  })
  await page.goto('/en-US/transactions')
  const link = page.getByRole('link', { name: /Sort transactions/ })
  await expect(link).toContainText('2')
  await page.goto('/en-US/sorting?section=proposals')
  await expect(page.getByRole('heading', { name: /Archery/ })).toBeVisible()
  const approve = page.getByRole('button', { name: 'Accept proposal' })
  await approve.focus()
  await page.keyboard.press('Enter')
  await expect.poll(() => pending).toBe(false)
  await expect(approve).toBeHidden()
  await page.goto('/en-US/transactions')
  await expect(link).toHaveText('0 Sort transactions')
})

for (const locale of ['en-US', 'de-DE'] as const) {
  const de = locale === 'de-DE'
  for (const suggested of [0, 2]) {
    test(`says what an empty section waits for with ${suggested} suggestions in ${locale}`, async ({
      page,
      context,
    }) => {
      await signIn(context)
      await page.route('**/v1/spaces/*/sorting**', (route) =>
        route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: '2026-01-02T00:00:00Z',
            unsorted: 0,
            suggested,
            recent: 0,
            proposals: 0,
            items: [],
            groups: [],
          },
        }),
      )
      await page.goto('/' + locale + '/sorting')
      const nothing = page.getByText(
        de
          ? 'Wenn ein Umsatz eine Kategorie braucht, findest du ihn hier.'
          : 'When a payment needs a category, you find it here.',
      )
      const other = page.getByText(
        de
          ? 'Wähle einen anderen Abschnitt, um weitere Umsätze zu sehen.'
          : 'Choose another section to see more payments.',
      )
      await expect(suggested ? other : nothing).toBeVisible()
      await expect(suggested ? nothing : other).toHaveCount(0)
    })
  }
}

test('keeps a distance between the icon and the name of a suggested category', async ({ page, context }) => {
  await signIn(context)
  await page.route('**/v1/spaces/*/sorting**', (route) =>
    route.fulfill({
      json: {
        since: '1970-01-01T00:00:00Z',
        through: '2026-01-02T00:00:00Z',
        unsorted: 0,
        suggested: 2,
        recent: 0,
        proposals: 0,
        items: [],
        groups: [
          {
            id: categoryId(personalSpace.id, 4),
            label: 'Green Grocer',
            category_id: categoryId(personalSpace.id, 3),
            count: 2,
            version: 'a'.repeat(64),
          },
        ],
      },
    }),
  )
  await page.goto('/en-US/sorting?section=suggested')
  const icon = page.getByRole('article').locator('[data-category-icon]')
  await expect(icon).toBeVisible()
  const gap = await icon.evaluate((element) => {
    const range = document.createRange()
    range.selectNodeContents(element.parentElement!)
    range.setStartAfter(element)
    return range.getBoundingClientRect().left - element.getBoundingClientRect().right
  })
  expect(gap).toBeGreaterThanOrEqual(4)
})
