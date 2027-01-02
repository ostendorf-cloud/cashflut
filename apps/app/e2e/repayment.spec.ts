// SPDX-License-Identifier: Elastic-2.0
import { personalSpace, householdSpace } from './data'
import { test, expect, signIn, expectAccessible, expectNoSidewaysScroll } from './fixtures'

test.use({ allowStatuses: [401, 503] })
for (const locale of ['en-US', 'de-DE']) {
  test('confirms and undoes a private repayment in ' + locale, async ({ page, context }) => {
    await signIn(context)
    const en = locale === 'en-US'
    if (!en) await page.setViewportSize({ width: 360, height: 800 })
    const id = '01970000-0000-7000-8000-000000000781'
    const payment = '01970000-0000-7000-8000-000000000782'
    const link = '01970000-0000-7000-8000-000000000783'
    const booking_date = '2026-01-01'
    const currency = 'EUR'
    const space_id = personalSpace.id
    const allocation = {
      space_id,
      payment_id: payment,
      parts: [{ purchase_id: id, booking_date, recipient: 'Rail', amount: '50' }],
    }
    const proposal = {
      id: payment,
      booking_date,
      payer: 'Work',
      payer_reference: 'a'.repeat(64),
      currency,
      amount: '50',
      allocation,
    }
    let linked = false
    await page.route('**/v1/open-purchases*', (route) =>
      route.fulfill({
        json: {
          items: [
            {
              id,
              space_id: householdSpace.id,
              booking_date,
              age_days: 20,
              recipient: 'Rail',
              payer: 'Work',
              currency,
              booked: '100',
              remaining: '100',
            },
          ],
          totals: [{ currency, amount: '100' }],
          next_cursor: null,
        },
      }),
    )
    let enabled = false
    let retry = false
    await page.route('**/v1/repayment-settings*', (route) =>
      route.fulfill({
        json: {
          items: [{ id: link, space_id: personalSpace.id, payer: 'Work', confirmations: 3, enabled }],
          next_cursor: null,
        },
      }),
    )
    await page.route('**/v1/repayment-payers', (route) => {
      expect(route.request().postDataJSON()).toEqual({
        space_id: personalSpace.id,
        payer: 'Work',
        enabled: true,
      })
      if (!retry) {
        retry = true
        return route.fulfill({ status: 503, json: { code: 'unavailable' } })
      }
      enabled = true
      return route.fulfill({ status: 204 })
    })
    await page.route('**/v1/repayment-suggestions**', (route) => {
      if (route.request().method() === 'POST') {
        expect(route.request().postDataJSON()).toEqual(proposal)
        linked = true
        return route.fulfill({ status: 204 })
      }
      return route.fulfill({
        json: {
          items: linked ? [] : [proposal],
          next_cursor: null,
        },
      })
    })
    await page.route(
      (url) => url.pathname === '/v1/transactions/' + id,
      (route) =>
        route.fulfill({
          json: {
            id,
            space_id: householdSpace.id,
            account_name: 'Joint',
            booking_date,
            amount: '-100',
            counterparty_name: 'Rail',
            currency,
            purpose: '',
            repayment: {
              booked: '100',
              allocated: '0',
              available: '100',
              personal_available: linked ? '0' : '50',
              payer: 'Work',
              links: linked
                ? [
                    {
                      id: link,
                      transaction_id: payment,
                      space_id,
                      amount: '50',
                      booking_date,
                      source: 'automatic',
                    },
                  ]
                : [],
            },
          },
        }),
    )
    await page.route('**/v1/repayments/' + link, (route) => {
      linked = false
      return route.fulfill({ status: 204 })
    })
    await page.goto('/' + locale + '/transactions')
    const button = page.getByRole('button', { name: en ? 'Repayments' : 'Erstattungen', exact: true })
    await expect(button).toBeHidden()
    await page.getByRole('button', { name: en ? 'Filters' : 'Filter', exact: true }).click()
    await button.focus()
    await page.keyboard.press('Enter')
    const confirm = page.getByRole('button', { name: en ? /Confirm in / : /^In .* bestätigen/ })
    await expect(confirm).toBeVisible()
    await expectAccessible(page)
    await expectNoSidewaysScroll(page)
    const automatic = page.getByRole('switch', { name: /Work/ })
    await expect(automatic).toHaveAccessibleName(
      en ? /Automatic links for Work in .+/ : /Automatische Zuordnung für Work in .+/,
    )
    await automatic.press('Space')
    await expect(page.getByRole('alert').filter({ hasText: /./ }).first()).toBeVisible()
    await expect(automatic).not.toBeChecked()
    await automatic.press('Space')
    await expect(automatic).toBeChecked()
    await confirm.press('Enter')
    await expect(confirm).toBeHidden()
    await page.getByRole('button', { name: /Rail ·/ }).press('Enter')
    const name = en ? 'Undo link' : 'Zuordnung aufheben'
    const undo = page.getByRole('button', { name, exact: true })
    await expect(undo).toBeVisible()
    await expect(page.getByText(en ? 'Automatic' : 'Automatisch', { exact: true })).toBeVisible()
    // A button is as wide as its text, not as the card.
    const field = page.getByLabel(en ? 'Search incoming payments' : 'Eingänge suchen')
    const width = (await field.boundingBox())!.width
    for (const text of en ? ['Search', 'Expect repayment'] : ['Suchen', 'Erstattung erwarten']) {
      const wide = page.getByRole('button', { name: text, exact: true })
      expect((await wide.boundingBox())!.width).toBeLessThan(width * 0.75)
    }
    await expectAccessible(page)
    await expectNoSidewaysScroll(page)
    await undo.press('Enter')
    await page.getByRole('alertdialog').getByRole('button', { name }).press('Enter')
    await expect(page.getByRole('alertdialog')).toBeHidden()
    await expect(undo).toBeHidden()
    expect(linked).toBe(false)
  })
}

test('opens repayments for the booking shown in the side panel', async ({ page, context }) => {
  await signIn(context)
  await page.goto('/en-US/transactions')
  const booking = page.locator('[data-booking]').filter({ hasText: 'Corner Bakery' }).first()
  const id = await booking.getAttribute('data-booking')
  await booking.press('Enter')
  await page.getByRole('dialog').getByRole('link', { name: 'Repayments' }).click()
  await expect(page).toHaveURL('/en-US/transactions?repayment=' + id)
})
