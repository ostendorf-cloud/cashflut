// SPDX-License-Identifier: Elastic-2.0
import { id } from './data'
import { expect, expectNoSidewaysScroll, signIn, test, expectAccessible } from './fixtures'
import type { Page } from '@playwright/test'

test.beforeEach(({ context }) => signIn(context))
async function choose(page: Page, name: string) {
  await page.locator('#layout-menu button').click()
  await page.getByRole('menuitemradio', { name, exact: true }).click()
}
for (const de of [false, true]) {
  test('copies and restores personal arrangements ' + (de ? 'de' : 'en'), async ({ page, browser }) => {
    const url = de ? '/de-DE/accounts' : '/en-US/accounts'
    await page.goto(url)
    const done = page.getByRole('button', { name: de ? 'Fertig' : 'Done', exact: true })
    const title = page.locator('#layout-name')
    const menu = page.locator('#layout-menu button')
    await choose(page, de ? 'Neue Anordnung' : 'New arrangement')
    await title.fill('North')
    const daily = page.getByRole('region', { name: de ? 'Tägliche Konten' : 'Daily accounts' })
    const savings = page.getByRole('region', { name: de ? 'Sparen' : 'Savings' })
    const row = page.getByRole('button', { name: /Joint account/ })
    await row.dragTo(savings, { targetPosition: { x: 10, y: 15 } })
    await expect(savings).toContainText('Joint account')
    await done.click()
    await expect(menu).toHaveText('North')
    await choose(page, de ? 'Neue Anordnung' : 'New arrangement')
    await title.fill('South')
    await page.setViewportSize({ width: 390, height: 844 })
    await expectNoSidewaysScroll(page)
    await row.press('Enter')
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('spinbutton').fill('1')
    await dialog.getByRole('button', { name: de ? 'Verschieben' : 'Move', exact: true }).click()
    await expect(savings.getByRole('button', { name: /account|savings/ }).first()).toHaveAccessibleName(
      /Joint account/,
    )
    await done.click()
    await expect(menu).toHaveText('South')
    await choose(page, de ? 'Umbenennen' : 'Rename')
    await title.fill('West')
    await done.click()
    await expect(menu).toHaveText('West')
    await page.reload()
    await expect(menu).toHaveText('West')
    const second = await browser.newContext()
    try {
      await signIn(second)
      const other = await second.newPage()
      await other.goto(url)
      await expect(other.locator('#layout-menu button')).toHaveText('West')
    } finally {
      await second.close()
    }
    await choose(page, 'North')
    await expect(menu).toHaveText('North')
    await expect(savings.getByRole('link').first()).toHaveText('Holiday savings')
    await expect(daily).not.toContainText('Joint account')
    const deletion = de ? 'Löschen' : 'Delete'
    await choose(page, deletion)
    const alert = page.getByRole('alertdialog')
    await alert.getByRole('button', { name: de ? 'Abbrechen' : 'Cancel' }).press('Enter')
    await expect(menu).toBeFocused()
    await choose(page, deletion)
    await alert.getByRole('button', { name: deletion }).press('Enter')
    await expect(menu).toBeFocused()
    await expect(menu).toHaveText(de ? 'Kontoart' : 'Account type')
    await expect(daily).toContainText('Joint account')
    await choose(page, 'West')
    await savings.getByRole('link', { name: 'Joint account' }).click()
    await expect(page.getByRole('heading', { level: 1 })).toHaveText('Joint account')
  })
}
test.describe('save failure', () => {
  test.use({ allowStatuses: [401, 500] })
  test('keeps edits after failure', async ({ page }) => {
    await page.goto('/en-US/accounts')
    await choose(page, 'New arrangement')
    await page.locator('#layout-name').fill('Keep')
    await expectAccessible(page)
    await page.route(
      '**/v1/account-arrangements',
      (route) => route.fulfill({ status: 500, json: { code: 'internal' } }),
      { times: 1 },
    )
    const done = page.getByRole('button', { name: 'Done', exact: true })
    await done.click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(page.locator('#layout-name')).toHaveValue('Keep')
    const warning = page.waitForEvent('dialog')
    const reload = page.evaluate(() => window.location.reload())
    const dialog = await warning
    expect(dialog.type()).toBe('beforeunload')
    await dialog.dismiss()
    await reload
    await expect(page.locator('#layout-name')).toHaveValue('Keep')
    let release!: () => void
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route(
      '**/v1/account-arrangements',
      async (route) => {
        await gate
        await route.continue()
      },
      { times: 1 },
    )
    const pending = page.waitForRequest((r) => r.method() === 'PUT')
    await done.click()
    await pending
    await expect(page.locator('#layout-name')).toBeDisabled()
    await expect(page.locator('#add-group')).toBeDisabled()
    await expect(page.locator('[inert] input').first()).toBeAttached()
    release()
    await expect(page.locator('#layout-menu button')).toHaveText('Keep')
  })
})

test.describe('phone positions', () => {
  test.use({ hasTouch: true, viewport: { width: 390, height: 844 } })
  test('moves by touch and uses the order on Net Worth', async ({ page }) => {
    await page.goto('/en-US/accounts')
    await choose(page, 'New arrangement')
    await page.locator('#layout-name').fill('Travel')
    await page
      .getByRole('region', { name: 'Savings' })
      .getByRole('button', { name: 'Move', exact: true })
      .tap()
    const panel = page.getByRole('dialog')
    await panel.getByRole('combobox').selectOption({ label: 'Daily accounts' })
    await panel.getByRole('spinbutton').fill('1')
    await panel.getByRole('button', { name: 'Move', exact: true }).tap()
    await expect(page.getByRole('region', { name: 'Daily accounts' })).toContainText('Holiday savings')
    await page.getByRole('button', { name: 'Done', exact: true }).tap()
    await expect(page.locator('#layout-menu button')).toHaveText('Travel')
    await choose(page, 'Name')
    const links = page.getByRole('main').locator('li a[href*="/accounts/"]')
    await expect(links.first()).toHaveText('Everyday account')
    await choose(page, 'Manual order')
    await expect(links.first()).toHaveText('Holiday savings')
    const names = await links.allTextContents()
    await page.goto('/en-US/net-worth')
    await expect(links).toHaveText(names)
    await page.getByRole('button', { name: 'All', exact: true }).click()
    await page.reload()
    await expect(links).toHaveText(names)
  })
})

test.describe('concurrent changes', () => {
  test.use({ allowStatuses: [401, 409] })
  test('reloads a competing selection and keeps the draft as a copy', async ({ page, context }) => {
    await page.goto('/en-US/accounts')
    await choose(page, 'New arrangement')
    await page.locator('#layout-name').fill('Draft')
    const other = await context.newPage()
    await other.goto('/en-US/accounts')
    await choose(other, 'New arrangement')
    await other.locator('#layout-name').fill('Other')
    await other.getByRole('button', { name: 'Done', exact: true }).click()
    await expect(other.locator('#layout-menu button')).toHaveText('Other')
    await other.close()
    const done = page.getByRole('button', { name: 'Done', exact: true })
    await done.click()
    await expect(page.getByRole('alert')).toContainText('another device')
    await expect(done).toBeDisabled()
    await page.getByRole('button', { name: 'Keep edits as a new arrangement' }).click()
    await done.click()
    await expect(page.locator('#layout-menu button')).toHaveText('Draft')
    await choose(page, 'Other')
    await expect(page.locator('#layout-menu button')).toHaveText('Other')
  })
})

test('reorders groups by keyboard and keeps accounts after deleting a group', async ({ page }) => {
  await page.goto('/en-US/accounts')
  await choose(page, 'New arrangement')
  await page.locator('#layout-name').fill('Week')
  await page.getByRole('button', { name: 'Add group' }).press('Enter')
  const names = page.getByRole('textbox', { name: 'Group name' })
  await expect(names.last()).toBeFocused()
  await names.last().fill('Weekend')
  const handle = page.getByRole('button', { name: 'Move Weekend' })
  await handle.press('Enter')
  const panel = page.getByRole('dialog')
  await panel.getByRole('spinbutton').fill('1')
  await panel.getByRole('button', { name: 'Move', exact: true }).press('Enter')
  await expect(names.first()).toHaveValue('Weekend')
  await expect(handle).toBeFocused()
  const savings = page.getByRole('region', { name: 'Savings' })
  await savings.getByRole('textbox').fill('Future')
  const remove = page.getByRole('region', { name: 'Future' }).getByRole('button', { name: 'Delete group' })
  await remove.press('Enter')
  const confirmation = page.getByRole('alertdialog')
  await confirmation.getByRole('button', { name: 'Cancel' }).press('Enter')
  await expect(remove).toBeFocused()
  await remove.press('Enter')
  await confirmation.getByRole('button', { name: 'Delete' }).press('Enter')
  await expect(page.getByRole('button', { name: 'Add group' })).toBeFocused()
  await page.getByRole('button', { name: 'Done', exact: true }).press('Enter')
  await expect(page.getByRole('region', { name: 'Not sorted' }).getByRole('link')).toHaveText(
    'Holiday savings',
  )
  await expect(page.getByRole('heading', { name: 'Weekend' })).toHaveCount(0)
})

test('shows a shared loan and the personal part as debts', async ({ page }) => {
  await page.route(/\/v1\/accounts(\?.*)?$/, async (route) => {
    const response = await route.fetch()
    const data = await response.json()
    const joint = data.items.find((item: { name: string }) => item.name === 'Joint account')
    joint.kind = 'loan'
    await route.fulfill({ response, json: data })
  })
  await page.goto('/en-US/accounts')
  const loans = page.getByRole('region', { name: 'Loans' })
  await expect(loans.getByRole('listitem')).toContainText('-€3,456.78')
  await expect(loans.getByRole('listitem')).toContainText('your part -€1,728.39')
})

for (const duringEdit of [false, true]) {
  test(
    'prunes placements in every layout ' + (duringEdit ? 'during editing' : 'after deletion'),
    async ({ page }) => {
      await page.goto('/en-US/accounts')
      const done = page.getByRole('button', { name: 'Done', exact: true })
      const menu = page.locator('#layout-menu button')
      const writes: import('../app/composables/useAccountOrder').Preferences[] = []
      page.on('request', (r) => {
        if (r.method() === 'PUT' && r.url().endsWith('/account-arrangements')) writes.push(r.postDataJSON())
      })
      for (const name of ['One', 'Two']) {
        await choose(page, 'New arrangement')
        await page.locator('#layout-name').fill(name)
        await done.click()
        await expect(menu).toHaveText(name)
      }
      const original = writes[1]!.arrangements
      expect(original[0]).toEqual(writes[0]!.arrangements[0])
      const ids = original.flatMap((a) => [a.id, ...a.groups.map((g) => g.id)])
      expect(new Set(ids).size).toBe(ids.length)
      for (const id of ids) expect(id).toMatch(/^[a-f0-9-]{14}7...-[89ab]/)
      const savings = page.getByRole('link', { name: 'Holiday savings' })
      const removed = (await savings.getAttribute('href'))!.split('/').pop()
      if (duringEdit) {
        await choose(page, 'Edit')
        await page.locator('#layout-name').fill('Updated')
        await page.route(/\/v1\/accounts(\?.*)?$/, async (route) => {
          const response = await route.fetch()
          const data = await response.json()
          data.items = data.items.filter((item: { id: string }) => item.id !== removed)
          await route.fulfill({ response, json: data })
        })
        await done.click()
        await expect(menu).toHaveText('Updated')
      } else {
        await savings.click()
        await page.getByRole('button', { name: 'Delete account' }).click()
        const refresh = page.waitForRequest(
          (r) => r.method() === 'GET' && r.url().endsWith('/account-arrangements'),
        )
        await page.getByRole('alertdialog').getByRole('button', { name: 'Delete account' }).click()
        await refresh
        await choose(page, 'Amount')
        await expect(savings).toHaveCount(0)
      }
      await expect.poll(() => writes.length).toBe(3)
      for (const [i, a] of original.entries()) {
        const updated = writes[2]!.arrangements[i]!
        expect(updated.id).toBe(a.id)
        expect(updated.groups).toEqual(
          a.groups.map((g) => ({ ...g, accounts: g.accounts.filter((id) => id !== removed) })),
        )
      }
    },
  )
}

test.describe('Net Worth ordering', () => {
  test.use({ allowStatuses: [401, 500] })
  for (const failed of ['accounts', 'account-arrangements']) {
    test('retries ' + failed + ' before showing balances', async ({ page }) => {
      let failing = true
      await page.route(/\/v1\/(accounts|account-arrangements)(\?.*)?$/, async (route) => {
        const resource = new URL(route.request().url()).pathname.split('/').pop()
        if (failing && resource === failed) {
          return route.fulfill({
            status: 500,
            contentType: 'application/problem+json',
            json: { status: 500, title: 'Internal error', code: 'internal' },
          })
        }
        if (resource === 'accounts') return route.continue()
        return route.fulfill({
          json: {
            revision: 1,
            selected: id(800),
            sort: 'manual',
            arrangements: [{ id: id(800), name: 'Saved', groups: [], unsorted: [id(103), id(102), id(101)] }],
          },
        })
      })
      await page.route('**/v1/net-worth?*', async (route) => {
        const response = await route.fetch()
        const data = await response.json()
        const accounts = data.currencies[0].accounts.map((a: { id: string; name: string }) => ({
          ...a,
          amount: null,
        }))
        await route.fulfill({
          response,
          json: {
            ...data,
            missing_currencies: [{ currency: 'USD', accounts_missing: accounts.length, accounts }],
          },
        })
      })
      await page.goto('/en-US/net-worth')
      const retry = page.getByRole('button', { name: 'Try again' })
      await expect(retry).toBeVisible()
      const links = page.getByRole('main').locator('li a[href*="/accounts/"]')
      await expect(links).toHaveCount(0)
      failing = false
      await retry.click()
      const order = ['Joint account', 'Holiday savings', 'Everyday account', 'Shared card']
      await expect(links).toHaveText([...order, ...order])
    })
  }
})
