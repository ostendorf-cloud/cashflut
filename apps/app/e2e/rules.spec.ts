// SPDX-License-Identifier: Elastic-2.0

import type { Page } from '@playwright/test'
import { categoryId, householdSpace, personalSpace } from './data'
import { apiOrigin, expect, expectAccessible, expectNoSidewaysScroll, signIn, test } from './fixtures'

const texts = {
  'en-US': {
    search: 'Name, category or condition',
    tabs: ['All', 'Expenses', 'Income'],
    cost: 'Expense',
    none: 'No rule found',
    all: 'Show all rules',
    name: 'Name contains',
    status: ['4 transactions match', '2 change'],
    fast: '3 transactions match',
    both: 'Both',
    after: 'Nothing changes',
    more: 'Show more matches',
    becomes: 'becomes Einkaufen',
    was: /previously Sonstiges/,
    stays: 'stays',
    save: 'Save',
    iban: 'IBAN of the other side',
    targetError: 'Remove the IBAN. A rule for a person only sorts transactions without one.',
    advanced: 'IBAN, merchant type and priority',
  },
  'de-DE': {
    search: 'Name, Kategorie oder Bedingung',
    tabs: ['Alle', 'Ausgaben', 'Einnahmen'],
    cost: 'Ausgabe',
    none: 'Keine Regel gefunden',
    all: 'Alle Regeln zeigen',
    name: 'Name enthält',
    status: ['4 Umsätze passen', '2 ändern sich'],
    fast: '3 Umsätze passen',
    both: 'Beides',
    after: 'Nichts ändert sich',
    more: 'Weitere Treffer anzeigen',
    becomes: 'wird Einkaufen',
    was: /bisher Sonstiges/,
    stays: 'bleibt',
    save: 'Speichern',
    iban: 'IBAN der Gegenseite',
    targetError: 'Entferne die IBAN. Eine Regel für eine Person sortiert nur Umsätze ohne IBAN.',
    advanced: 'IBAN, Branche und Priorität',
  },
}
const names = ['Erstattungen', 'Einkaufen', 'Lebensmittel', 'Miete', 'Gehalt', 'Streaming', 'Auto']

const rows = (page: Page) => page.getByRole('main').getByRole('list').first().getByRole('listitem')

for (const locale of ['en-US', 'de-DE'] as const) {
  const text = texts[locale]
  test.describe(`the rules in ${locale}`, () => {
    test.beforeEach(async ({ page, context, request }) => {
      await signIn(context)
      await request.post(`${apiOrigin}/__mock/rules-picture`)
      await page.goto(`/${locale}/rules`)
      await expect(rows(page)).toHaveCount(7)
    })
    const tab = (page: Page, n: number, count: number) =>
      page.getByRole('button', { name: `${text.tabs[n]} ${count}`, exact: true })

    test('keeps the order, counts and filters', async ({ page }) => {
      for (const [i, name] of names.entries()) await expect(rows(page).nth(i)).toContainText(name)
      await expect(tab(page, 0, 7)).toHaveAttribute('aria-pressed', 'true')
      await expect(tab(page, 1, 5)).toBeVisible()
      await expectAccessible(page)
      await tab(page, 2, 3).click()
      await expect(rows(page)).toHaveCount(3)
      // The rule for both directions stays.
      await expect(rows(page).nth(2)).toContainText('Streaming')
      await expect(page).toHaveURL(/\?direction=income$/)
      await page.reload()
      await expect(rows(page)).toHaveCount(3)

      const search = page.getByRole('searchbox', { name: text.search })
      await search.fill('musterKAUF')
      await expect(rows(page)).toHaveCount(1)
      await expect(tab(page, 0, 2)).toBeVisible()
      await expect(tab(page, 1, 1)).toBeVisible()
      await tab(page, 0, 2).click()
      await expect(rows(page)).toHaveCount(2)
      await search.fill('5541')
      await expect(rows(page)).toHaveText(/Auto/)
      await search.fill('streaming')
      await expect(rows(page)).toHaveText(/Streaming/)
      await expect(rows(page)).not.toContainText(text.cost)
      await search.fill('xyz')
      await expect(page.getByText(text.none)).toBeVisible()
      // What a person looks for can be a name, so it stays out of the address.
      expect(page.url()).not.toContain('xyz')
      await page.getByRole('button', { name: text.all }).click()
      await expect(rows(page)).toHaveCount(7)
    })

    test('shows what a rule changes and does it', async ({ page, request }) => {
      const row = rows(page).nth(1).getByRole('button')
      await row.click()
      const panel = page.getByRole('dialog')
      // The category field has a status too.
      const status = panel.getByRole('status').last()
      for (const part of text.status) await expect(status).toContainText(part)
      const payments = panel.getByRole('list').getByRole('listitem')
      await expect(payments.nth(0)).toContainText(text.becomes)
      await expect(payments.nth(0)).toContainText(text.was)
      await expect(payments.nth(1)).toContainText(text.becomes)
      await expect(payments.nth(2)).toContainText(text.stays)
      await expectNoSidewaysScroll(page)
      await expectAccessible(page)
      // The choice made by hand is the last match and stays.
      await panel.getByRole('button', { name: text.more }).click()
      await expect(payments).toHaveCount(4)
      await expect(payments.nth(3)).toContainText('Lebensmittel')
      await expect(payments.nth(3)).toContainText(text.stays)

      // For both directions the refund matches too, and the newer rule for income still wins it.
      await panel.getByRole('button', { name: text.both }).click()
      await expect(status).toContainText('5')
      await expect(payments.nth(1)).toContainText('Erstattungen')
      await expect(payments.nth(1)).toContainText(text.stays)
      await panel.getByRole('button', { name: text.tabs[1], exact: true }).click()
      await expect(status).toContainText(text.status[0]!)
      await panel.getByRole('button', { name: text.save }).click()
      await expect(panel).toBeHidden()
      await expect(row).toBeFocused()
      // What was saved is what the preview said.
      await row.click()
      await expect(status).toContainText(text.after)
      await expect(payments.nth(0)).toContainText('Einkaufen')
      await expect(payments.nth(0)).toContainText(text.stays)
      const stored = await request.get(`${apiOrigin}/__mock/sent`)
      expect(await stored.json()).toMatchObject({ direction: 'cost', counterparty: 'Musterkauf' })
    })

    test('ignores the answer to an earlier edit', async ({ page }) => {
      const held: (() => void)[] = []
      await page.route('**/v1/category-rules/preview', async (route) => {
        const name = route.request().postDataJSON().counterparty
        if (name === 'slow') await new Promise<void>((resolve) => held.push(resolve))
        await route.fulfill({
          json: { matched: name === 'slow' ? 99 : 3, changed: 1, items: [], version: 'a'.repeat(64) },
        })
      })
      await rows(page).nth(1).getByRole('button').click()
      const panel = page.getByRole('dialog')
      const field = panel.getByLabel(text.name)
      await field.fill('slow')
      await expect.poll(() => held.length).toBe(1)
      await field.fill('fast')
      await expect(panel.getByRole('status').last()).toContainText(text.fast)
      held[0]!()
      await page.waitForTimeout(200)
      await expect(panel.getByRole('status').last()).toContainText(text.fast)
    })

    test('opens the section with a wrong or a filled field', async ({ page }) => {
      const panel = page.getByRole('dialog')
      await rows(page).nth(4).getByRole('button').click()
      await expect(panel.getByLabel(text.iban)).toHaveValue('DE00000000000000000000')
      await page.keyboard.press('Escape')
      await expect(panel).toBeHidden()
      await rows(page).nth(1).getByRole('button').click()
      const section = panel.getByRole('button', { name: text.advanced })
      await expect(section).toHaveAttribute('aria-expanded', 'false')
      await section.click()
      await panel.getByLabel(text.iban).fill('DE-1')
      await section.click()
      await panel.getByRole('button', { name: text.save }).click()
      await expect(panel.getByLabel(text.iban)).toHaveAttribute('aria-invalid', 'true')
    })
  })
}

test.describe('a rule of the household', () => {
  test('names a person only for contributions and without an IBAN', async ({ page, context }) => {
    await signIn(context)
    await page.route('**/v1/categories?*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      data.items.push({
        id: categoryId(householdSpace.id, 40),
        space_id: householdSpace.id,
        parent_id: null,
        kind: 'contribution',
        key: 'contributions',
        name: null,
      })
      await route.fulfill({ response, json: data })
    })
    await page.route('**/v1/category-rules/preview', (route) =>
      route.fulfill({ json: { matched: 0, changed: 0, items: [], version: 'a'.repeat(64) } }),
    )
    await page.goto(`/en-US/rules?space=${householdSpace.id}`)
    await page.getByRole('button', { name: 'Create rule' }).click()
    const panel = page.getByRole('dialog')
    const category = panel.getByRole('combobox', { name: 'Sort into' })
    await expect(panel.getByLabel('Contribution from')).toHaveCount(0)
    await category.fill('Contributions')
    await page.getByRole('option', { name: 'Contributions of members' }).click()
    await panel.getByLabel('Contribution from').selectOption({ index: 1 })
    await panel.getByLabel('Name contains').fill('Alex')
    await expect(panel.getByRole('button', { name: /^Expect repayments .* Alex$/ })).toBeVisible()
    await panel.getByRole('button', { name: texts['en-US'].advanced }).click()
    await panel.getByLabel(texts['en-US'].iban).fill('DE02120300000000202051')
    await expect(panel.getByText(texts['en-US'].targetError)).toBeVisible()
    await expectAccessible(page)
    await panel.getByLabel(texts['en-US'].iban).fill('')
    await panel.getByRole('button', { name: 'Income', exact: true }).click()
    await page.route('**/v1/category-rules', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback()
      const body = route.request().postDataJSON()
      expect(body).toMatchObject({ direction: 'income', counterparty: 'Alex', user_id: expect.any(String) })
      await route.fulfill({
        status: 201,
        json: { ...body, id: body.category_id, space_id: householdSpace.id },
      })
    })
    await panel.getByRole('button', { name: 'Save' }).click()
    await expect(panel).toBeHidden()
  })

  test('lists the rules of the chosen space', async ({ page, context }) => {
    await signIn(context)
    await page.goto('/en-US/rules')
    await expect(page.getByRole('main').getByText('Green Grocer')).toBeVisible()
    await page.getByRole('combobox', { name: 'Area' }).selectOption(householdSpace.id)
    await expect(page.getByText('No rules yet')).toBeVisible()
    await page.getByRole('combobox', { name: 'Area' }).selectOption(personalSpace.id)
    await expect(page.getByRole('main').getByText('Green Grocer')).toBeVisible()
  })
})
