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
      let single = true
      let active = true
      let acknowledged = false
      let through = '2026-01-02T00:00:00Z'
      await page.route('**/v1/spaces/*/sorting**', async (route) => {
        const req = route.request()
        if (req.method() === 'POST') {
          const body = req.postDataJSON()
          if (body.action === 'acknowledge') acknowledged = true
          if (body.run_id === run && body.transaction_id === item.id) single = false
          else if (body.run_id === run && body.version === 'a'.repeat(64)) active = false
          return route.fulfill({ status: 204 })
        }
        const params = new URL(req.url()).searchParams
        const section = params.get('section')
        return route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: params.get('through') ?? through,
            unsorted: 0,
            suggested: 0,
            proposals: 0,
            recent: active ? 1 : 0,
            items:
              single && params.has('reference') && params.has('through') && params.has('since') ? [item] : [],
            groups:
              active && section === 'recent'
                ? [
                    {
                      id: run,
                      label: '',
                      applied_at: '2026-01-01T00:00:00Z',
                      count: 1,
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
      await page.getByRole('button', { name: de ? 'Kategorie ändern' : 'Change category' }).click()
      await expect(page.getByRole('dialog')).toContainText(
        de ? 'Automatisch vom Modell zugeordnet.' : 'Applied automatically by the model.',
      )
      let corrected = false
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
      await page.goBack()
      await expect(page).toHaveURL(/through=/)
      await page.getByRole('button', { name: de ? 'Umsätze anzeigen' : 'Show payments' }).click()
      await page.getByRole('button', { name: de ? 'Rückgängig' : 'Undo', exact: true }).click()
      await expect.poll(() => single).toBe(false)
      await expect(origin).toBeHidden()
      await page.getByRole('button', { name: de ? /^Unsortiert/ : /^Unsorted/ }).click()
      await expect(page).toHaveURL(/section=unsorted/)
      through = '2026-01-03T00:00:00Z'
      await page.getByRole('button', { name: de ? /Seit dem letzten Besuch/ : /Since last visit/ }).click()
      await expect(page).toHaveURL(/through=2026-01-03/)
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
  await page.goto('/en-US/sorting?section=proposals')
  const link = page.getByRole('link', { name: /Sort transactions/ })
  await expect(link).toContainText('2')
  await expect(page.getByRole('heading', { name: /Archery/ })).toBeVisible()
  const approve = page.getByRole('button', { name: 'Accept proposal' })
  await approve.focus()
  await page.keyboard.press('Enter')
  await expect.poll(() => pending).toBe(false)
  await expect(link).not.toContainText('2')
  await expect(approve).toBeHidden()
})
