// SPDX-License-Identifier: Elastic-2.0

import { expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures'
import { personalSpace, categoryId } from './data'

for (const locale of ['en-US', 'de-DE'] as const) {
  test.describe(locale, () => {
    const de = locale === 'de-DE'
    test.use({ hasTouch: de, viewport: { width: 360, height: 800 } })
    test('review automatic sorting', async ({ page, context }) => {
      await signIn(context)
      const run = categoryId(personalSpace.id, 3)
      let active = true
      let acknowledged = false
      await page.route('**/v1/spaces/*/sorting**', async (route) => {
        const req = route.request()
        if (req.method() === 'POST') {
          const body = req.postDataJSON()
          if (body.action === 'acknowledge') acknowledged = true
          if (body.run_id === run) active = false
          return route.fulfill({ status: 204 })
        }
        const section = new URL(req.url()).searchParams.get('section')
        return route.fulfill({
          json: {
            since: '1970-01-01T00:00:00Z',
            through: '2026-01-02T00:00:00Z',
            unsorted: 0,
            suggested: 0,
            proposals: 0,
            recent: active ? 1 : 0,
            items: [],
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
