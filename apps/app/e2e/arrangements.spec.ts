// SPDX-License-Identifier: Elastic-2.0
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
    page.once('dialog', (d) => d.accept())
    await choose(page, de ? 'Löschen' : 'Delete')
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
    await done.click()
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
  page.once('dialog', (d) => d.accept())
  await page
    .getByRole('region', { name: 'Future' })
    .getByRole('button', { name: 'Delete group' })
    .press('Enter')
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
