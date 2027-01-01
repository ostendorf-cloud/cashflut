// SPDX-License-Identifier: Elastic-2.0

// The pages and states that layout.spec.ts measures. Every file below app/pages has one entry, with
// its cases or with the reason why it has nothing to measure. Add a case for each new panel or
// dialog that a main action opens.
import type { Locator, Page } from '@playwright/test'
import { categoryId, id, personalSpace } from './data'

/** A button by its name, or any other action. */
type Step = string | RegExp | ((page: Page) => Promise<unknown>)
type Shown = (page: Page) => Locator

export interface LayoutCase {
  name: string
  /** The address that the browser opens. */
  url: string
  /** The path that it ends on, when that is another one. */
  lands?: string | RegExp
  signedOut?: boolean
  /** Changes of the mock data. */
  mock?: readonly string[]
  /** Runs once, before the first visit. */
  prepare?: (page: Page) => Promise<unknown>
  /** What a person does on the page, in order. */
  steps?: readonly Step[]
  /** What the steps open. It must stay open at every width. */
  overlay?: 'dialog' | 'alertdialog' | 'menu'
  /** Content that is there only when the page or its overlay holds data. */
  shows: Shown
}

export type LayoutEntry = { file: string } & ({ cases: readonly LayoutCase[] } | { excluded: string })

const everyday = id(101)
const savings = id(102)
const joint = id(103)
const fragment = '#' + 'A'.repeat(43)

const text =
  (value: string | RegExp): Shown =>
  (page) =>
    page.getByText(value).filter({ visible: true }).first()
const heading =
  (name: string | RegExp): Shown =>
  (page) =>
    page.getByRole('heading', { name }).first()
const button =
  (name: string | RegExp): Shown =>
  (page) =>
    page.getByRole('button', { name }).first()
const link =
  (name: string | RegExp): Shown =>
  (page) =>
    page.getByRole('link', { name }).first()
const field =
  (name: string | RegExp): Shown =>
  (page) =>
    page.getByLabel(name).first()
const summary =
  (name: string | RegExp): Shown =>
  (page) =>
    page.locator('summary').filter({ hasText: name }).first()
const item =
  (name: string): Shown =>
  (page) =>
    page.getByRole('menuitem', { name, exact: true })

const click = (target: Shown) => (page: Page) => target(page).click()

function shown(name: string, url: string, shows: Shown, more: Partial<LayoutCase> = {}): LayoutCase {
  return { name, url: '/en-US' + url, shows, ...more }
}
const panel = (name: string, url: string, steps: Step[], shows: Shown, more: Partial<LayoutCase> = {}) =>
  shown(name, url, shows, { steps, overlay: 'dialog', ...more })
const question = (name: string, url: string, steps: Step[], shows: Shown, more: Partial<LayoutCase> = {}) =>
  shown(name, url, shows, { steps, overlay: 'alertdialog', ...more })

/** Answers for the page that sorts payments, which has no groups in the mock. */
const sorting = (grouped: boolean) => (page: Page) =>
  page.route('**/v1/spaces/*/sorting**', (route) => {
    const proposals = new URL(route.request().url()).searchParams.get('section') === 'proposals'
    const group = {
      id: categoryId(personalSpace.id, 4),
      label: 'Archery club',
      count: 2,
      version: 'a'.repeat(64),
      ...(proposals ? { kind: 'category' } : { category_id: categoryId(personalSpace.id, 4) }),
    }
    const payment = {
      id: id(1000),
      account_id: everyday,
      account_name: 'Everyday account',
      space_id: personalSpace.id,
      booking_date: '2026-01-02',
      amount: '-12.00',
      currency: 'EUR',
      counterparty_name: 'Archery club',
      counterparty_iban: '',
      purpose: 'Monthly fee',
      category_id: null,
      category_source: null,
      project_ids: [],
    }
    return route.fulfill({
      json: {
        since: '1970-01-01T00:00:00Z',
        through: '2026-01-02T00:00:00Z',
        unsorted: 2,
        suggested: 2,
        recent: 2,
        proposals: 1,
        items: grouped ? [] : [payment],
        groups: [group],
      },
    })
  })

/** Writes a question, whose conversation the visits then read. */
async function ask(page: Page) {
  await page.goto('/en-US/questions')
  await page.getByLabel('Your question').fill('What did groceries cost?')
  await page.getByRole('button', { name: 'Ask', exact: true }).click()
  await page.getByRole('heading', { level: 2, name: 'What did groceries cost?' }).waitFor()
}
const conversation = { mock: ['ask-on'], prepare: ask, lands: /^\/en-US\/questions\/[^/]+$/ }
const openConversation = click(link('What did groceries cost?'))

/** Goes the way of a person up to the mail with the link that deletes the account. */
async function requestDeletion(page: Page) {
  await page.goto('/en-US/account/verify' + fragment)
  await page.getByRole('button', { name: 'Verify email address' }).click()
  await page.getByText(/Address verified/).waitFor()
  await page.goto('/en-US/account?panel=delete')
  await page.getByRole('button', { name: 'Delete account', exact: true }).click()
  await page.getByRole('dialog').last().getByRole('button', { name: 'Example ID' }).click()
  await page.getByRole('dialog').last().getByRole('button', { name: 'Send link' }).click()
  await page.getByRole('dialog').waitFor({ state: 'hidden' })
}

/** Uploads a file with one row that the import cannot read. */
async function preview(page: Page) {
  await page.getByLabel('File from your bank').setInputFiles({
    name: 'turnover.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('Day;Payee;Amount\n'),
  })
  await page.getByRole('combobox', { name: 'Date format' }).selectOption('DD.MM.YYYY')
  await page.getByRole('button', { name: 'Update preview' }).click()
}

const withProvider = { url: '/en-US/sign-in', lands: '/account/return', signedOut: true }
const atProvider = 'Sign in with Example ID'
const payment = '/transactions/' + id(1000)
const own = { mock: ['tax-marks'] }

export const entries: LayoutEntry[] = [
  {
    file: 'index.vue',
    cases: [
      shown('overview', '', heading('Available money')),
      shown('overview household', '', heading('Available money'), { steps: ['Household'] }),
      shown('overview calculation', '', link('Everyday account'), {
        steps: [click(summary('How is this calculated?'))],
      }),
      panel('overview report', '', [/^Month and account/], field('Account')),
      panel('overview accounts', '', ['Dates and accounts'], text('Everyday account')),
    ],
  },
  {
    file: 'budgets.vue',
    cases: [
      shown('budgets', '/budgets', button(/Details for .*Groceries/)),
      panel('budget create', '/budgets', ['Create budget'], field('Category')),
      panel('budget details', '/budgets', [/Details for .*Groceries/], button(/^Change/)),
      panel('budget change', '/budgets', [/Details for .*Groceries/, /^Change/], button('Save')),
      question('budget delete', '/budgets', [/Details for .*Groceries/, /^Delete/], button('Delete budget')),
    ],
  },
  {
    file: 'contracts.vue',
    cases: [
      shown('contracts', '/contracts', button('Phone plan')),
      shown('contracts household', '/contracts', button(/Home internet/), { steps: ['Household'] }),
      shown('contracts all kinds', '/contracts', button(/Phone plan/), {
        mock: ['contracts-picture'],
        steps: ['All'],
      }),
      shown('contracts ended', '/contracts', button('Old gym'), {
        steps: [click(summary('Ended contracts'))],
      }),
      panel('contract details', '/contracts', ['Phone plan'], button('Documents Phone plan')),
      panel('contract change', '/contracts', ['Phone plan', /^Change/], button('Save')),
      panel('contract documents', '/contracts', ['Phone plan', /^Documents/], button(/^Download/)),
      question(
        'contract document delete',
        '/contracts',
        ['Phone plan', /^Documents/, /^Delete the document/],
        button('Delete document'),
      ),
      question('contract delete', '/contracts', ['Phone plan', /^Delete/], button('Delete')),
      panel('contract confirm suggestion', '/contracts', ['Confirm Streaming Box'], field('Name')),
      question('contract reject suggestion', '/contracts', ['Dismiss Streaming Box'], button('Reject')),
    ],
  },
  {
    file: 'goals.vue',
    cases: [
      shown('goals', '/goals', button('Details for Summer holiday')),
      panel('goal create', '/goals', ['Create goal'], field('Name')),
      panel('goal details', '/goals', ['Details for Summer holiday'], button(/^Change/)),
      panel('goal change', '/goals', ['Details for Summer holiday', /^Change/], button('Save')),
      question('goal delete', '/goals', ['Details for Summer holiday', /^Delete/], button('Delete goal')),
    ],
  },
  {
    file: 'net-worth.vue',
    cases: [
      shown('net worth', '/net-worth', link('Everyday account')),
      shown('net worth household', '/net-worth', link('Joint account'), { steps: ['Household'] }),
      shown('net worth table', '/net-worth', (page) => page.getByRole('table').first(), {
        steps: [click(summary('Show as table'))],
      }),
    ],
  },
  {
    file: 'forecast.vue',
    cases: [
      shown('forecast', '/forecast', heading('Per month')),
      shown('forecast household', '/forecast', heading('Per month'), { steps: ['Household'] }),
      shown('forecast table', '/forecast', (page) => page.getByRole('table').first(), {
        steps: [click(summary('Show as table'))],
      }),
    ],
  },
  {
    file: 'statistics/index.vue',
    cases: [
      shown('statistics', '/statistics', heading('Largest counterparties')),
      shown('statistics household', '/statistics', heading('Largest counterparties'), {
        steps: ['Household'],
      }),
      shown('statistics table', '/statistics', (page) => page.getByRole('table').first(), {
        steps: ['Show as table'],
      }),
    ],
  },
  {
    file: 'statistics/transactions.vue',
    cases: [
      shown(
        'statistics transactions',
        '/statistics/transactions?currency=EUR&figure=spending',
        link('Green Grocer'),
      ),
    ],
  },
  {
    file: 'rules.vue',
    cases: [
      shown('rules', '/rules', button(/Frischmarkt/), { mock: ['rules-picture'] }),
      shown('rules examples', '/rules', button(/^Try example/), { steps: [/for new rules?$/] }),
      panel('rule create', '/rules', ['Create rule'], field('Sort into')),
      panel('rule change', '/rules', [/Frischmarkt/], field('Sort into'), { mock: ['rules-picture'] }),
      panel(
        'rule change more',
        '/rules',
        [/Frischmarkt/, /^IBAN, merchant type and priority/],
        field(/IBAN/),
        { mock: ['rules-picture'] },
      ),
      panel('rule example', '/rules', [/for new rules?$/, /^Try example/], field('Sort into')),
      question('rule delete', '/rules', [/Frischmarkt/, /^Delete/], button(/^Delete/), {
        mock: ['rules-picture'],
      }),
    ],
  },
  {
    file: 'sorting.vue',
    cases: [
      shown('sorting', '/sorting', heading(/Archery club/), { prepare: sorting(true) }),
      shown('sorting proposals', '/sorting?section=proposals', button('Accept proposal'), {
        prepare: sorting(true),
      }),
      shown('sorting payments', '/sorting?reference=' + id(70), button('Change category'), {
        prepare: sorting(false),
      }),
      panel(
        'sorting category',
        '/sorting?reference=' + id(70),
        ['Change category'],
        button('Save category'),
        { prepare: sorting(false) },
      ),
      question('sorting undo run', '/sorting?section=runs', ['Undo run'], button('Undo'), {
        prepare: sorting(true),
      }),
    ],
  },
  {
    file: 'categories.vue',
    cases: [
      shown('categories', '/categories', button(/^Living/)),
      panel('category create', '/categories', ['Create category'], field('Name')),
      panel('category change', '/categories', [/^Living/], button('Add subcategory')),
      panel('category create sub', '/categories', [/^Living/, 'Add subcategory'], field('Name')),
      panel('category delete', '/categories', [/^Living/, 'Delete'], button('Delete category')),
    ],
  },
  {
    file: 'connections.vue',
    cases: [
      shown('connections', '/connections', button(/^Demo Bank/)),
      shown('connections depots', '/connections', button(/^Demo Bank/), { mock: ['depots', 'accesses'] }),
      shown('connections bank', '/connections', text('Choose an Enable Banking access'), {
        mock: ['accesses'],
        steps: [/^Bank account/],
      }),
      shown('connections depot', '/connections', text('Redirect address for Parqet'), {
        steps: [/^Depot/],
      }),
      shown('connections access', '/connections', button('Delete application'), { steps: ['Manage'] }),
      shown('connections another access', '/connections', field('Application ID'), {
        steps: ['Add another access'],
      }),
      panel('connection details', '/connections', [/^Demo Bank/], text('Everyday account')),
      panel('connections add account', '/connections', [/^Add account/], field('Balance today')),
      question(
        'connections delete access',
        '/connections',
        ['Manage', 'Delete application'],
        button('Delete application'),
      ),
    ],
  },
  {
    file: 'household.vue',
    cases: [
      shown('household', '/household', link('Joint account')),
      shown('household received invitation', '/household', text('Flat share'), {
        mock: ['no-household', 'invitation'],
      }),
      shown('household menu', '/household', item('Rename household'), { steps: ['More'], overlay: 'menu' }),
      panel('household rename', '/household', ['More', click(item('Rename household'))], button('Save')),
      panel('household add person', '/household', ['More', click(item('Add person'))], field('Name')),
      panel(
        'household invitations',
        '/household',
        ['More', click(item('Invitations sent'))],
        text('sam@example.com'),
      ),
      question(
        'household leave',
        '/household',
        ['More', click(item('Leave household'))],
        button('Leave household'),
      ),
      panel('household invite', '/household', ['Invite person'], field('Email')),
      panel('household member', '/household', [/Sam/], heading('Sam')),
      panel('household shares', '/household', ['Change shares'], button('Save')),
      question('household withdraw', '/household', ['Withdraw kim@example.com'], button('Withdraw')),
    ],
  },
  {
    file: 'taxes.vue',
    cases: [
      shown('taxes', '/taxes', text('Desk Shop'), own),
      panel('tax kind add', '/taxes', ['Add kind'], field('Name'), own),
      panel('tax mark change', '/taxes', [/^Tax mark/], button('Save'), own),
    ],
  },
  {
    file: 'settings.vue',
    cases: [
      shown('settings general', '/settings', field('Bank consent ends soon')),
      shown('settings interest tax', '/settings', button('Save'), {
        steps: [click(summary('Interest tax estimate'))],
      }),
      shown('settings ai personal', '/settings?tab=ai', text('Model: example-model')),
      shown(
        'settings ai household',
        '/settings?tab=ai',
        (page) => page.getByRole('switch', { name: 'Use AI for the household Home' }),
        { steps: ['Household'] },
      ),
      shown('settings ai automatic', '/settings?tab=ai', field('How confident must the model be?'), {
        mock: ['operator-model'],
      }),
      shown('settings ai own model', '/settings?tab=ai', text('https://ai.example.com/v1'), {
        mock: ['both-models'],
      }),
      shown('settings ai own model household', '/settings?tab=ai', text('https://ai.example.com/v1'), {
        mock: ['both-models'],
        steps: ['Household'],
      }),
    ],
  },
  {
    file: 'account/index.vue',
    cases: [
      shown('account', '/account', button('Export data')),
      panel('account profile', '/account', ['Profile'], field('Name')),
      panel('account passkeys', '/account', ['Passkeys'], button(/passkey/i)),
      panel('account password', '/account', ['Password'], button('Set password')),
      panel('account authenticator', '/account', ['Authenticator app'], button(/Set up/)),
      panel('account provider', '/account', ['Sign-in provider'], text('alex@example.com')),
      panel('account export', '/account', ['Export data'], button(/Download|Export/)),
      panel('account delete', '/account', ['Review account deletion'], button('Delete account')),
      panel('account proof', '/account', ['Password', 'Set password'], button(/Example ID/)),
    ],
  },
  {
    file: 'account/delete.vue',
    cases: [
      shown('account delete link', '/account/delete' + fragment, button('Delete account for good'), {
        prepare: requestDeletion,
      }),
    ],
  },
  {
    file: 'account/verify.vue',
    cases: [
      shown('account verify link', '/account/verify' + fragment, button('Verify email address'), {
        signedOut: true,
      }),
    ],
  },
  {
    file: 'account/return.vue',
    cases: [
      {
        name: 'account return pending',
        ...withProvider,
        // The answer of the provider never arrives, so the page keeps its loading state.
        prepare: (page) => page.route('**/v1/oidc/results', () => {}),
        steps: [atProvider],
        shows: (page) => page.getByRole('main').getByRole('status').filter({ hasText: 'Loading' }),
      },
      {
        name: 'account return refused',
        ...withProvider,
        mock: ['provider?refused'],
        steps: [atProvider],
        shows: button('Try again'),
      },
      {
        name: 'account return second factor',
        ...withProvider,
        mock: ['provider?factor'],
        steps: [atProvider],
        shows: field(/Code/),
      },
      {
        name: 'account return proof',
        url: '/en-US/account',
        lands: '/account/return',
        steps: ['Password', 'Set password', /Example ID/],
        overlay: 'dialog',
        shows: field('New password'),
      },
    ],
  },
  {
    file: 'sign-in.vue',
    cases: [shown('sign-in', '/sign-in', button(atProvider), { signedOut: true })],
  },
  {
    file: 'questions/index.vue',
    cases: [
      shown('questions', '/questions', link('What did groceries cost?'), { mock: ['ask-on'], prepare: ask }),
      shown('questions off', '/questions', link('Open the settings')),
      shown('questions area', '/questions', field('Area for this question'), { mock: ['both-models'] }),
    ],
  },
  {
    file: 'questions/[id].vue',
    cases: [
      shown('question', '/questions', heading('Sums by category'), {
        ...conversation,
        steps: [openConversation],
      }),
      question(
        'question delete',
        '/questions',
        [openConversation, 'Delete conversation'],
        button('Delete conversation'),
        conversation,
      ),
    ],
  },
  {
    file: 'projects/index.vue',
    cases: [
      shown('projects', '/projects', link(/Summer trip/)),
      panel('project create', '/projects', ['Create project'], field('Name')),
    ],
  },
  {
    file: 'projects/[id].vue',
    cases: [
      shown('project', '/projects/' + id(800), link('Green Grocer')),
      shown('project closed', '/projects/' + id(802), heading('Old move')),
      panel('project change', '/projects/' + id(800), ['Change'], button('Save')),
      question('project delete', '/projects/' + id(800), ['Delete'], button('Delete project')),
    ],
  },
  {
    file: 'recipients/[id].vue',
    cases: [
      shown('recipient', '/recipients/' + id(1000), heading('Corner Bakery')),
      shown('recipient groups', '/recipients/' + id(1000), field('Group name'), { steps: ['Manage groups'] }),
    ],
  },
  {
    file: 'payments/[id].vue',
    cases: [
      shown('payments', '/payments/' + id(400), link(/Green Grocer|Corner Bakery/), {
        mock: ['contracts-picture'],
      }),
      shown('payments add', '/payments/' + id(400), field('Booked payment'), {
        mock: ['contracts-picture'],
        steps: ['Add payment'],
      }),
    ],
  },
  {
    file: 'import/[id].vue',
    cases: [
      shown('import', '/import/' + savings, field('File from your bank')),
      shown('import preview', '/import/' + savings, button('Import 2 transactions'), { steps: [preview] }),
    ],
  },
  {
    file: 'transactions/index.vue',
    cases: [
      shown('transactions', '/transactions', link('Green Grocer')),
      shown('transactions filters', '/transactions', button('Select transactions'), { steps: ['Filters'] }),
      panel('transactions category', '/transactions', [/^Category:/], button('Save category')),
      panel(
        'transactions project',
        '/transactions',
        [
          'Filters',
          'Select transactions',
          (page) => page.getByRole('list', { name: 'Booked' }).getByRole('checkbox').first().check(),
          'Add to project',
        ],
        field('Project'),
      ),
    ],
  },
  {
    file: 'transactions/[id].vue',
    cases: [
      panel('transaction', payment, [], link('Repayments')),
      panel('transaction category', payment, [/^Category:/], button('Save category')),
      panel('transaction projects', payment, ['Projects'], field('Project')),
      panel('transaction taxes', payment, ['Mark for taxes'], field('Tax year')),
      panel('transaction assign payment', payment, ['Assign payment'], button('Create contract')),
    ],
  },
  {
    file: 'transactions/pending/[id].vue',
    cases: [panel('transaction pending', '/transactions/pending/' + id(2000), [], text('Two tickets'))],
  },
  {
    file: 'accounts/index.vue',
    cases: [
      shown('accounts', '/accounts', link('Everyday account')),
      shown('accounts menu', '/accounts', text('New arrangement'), {
        steps: ['Account type'],
        overlay: 'menu',
      }),
      shown('accounts arrangement', '/accounts', button('Add group'), {
        steps: ['Account type', click(text('New arrangement'))],
      }),
      panel('accounts add', '/accounts', ['Add account'], field('Balance today')),
    ],
  },
  {
    file: 'accounts/[id].vue',
    cases: [
      shown('account connected', '/accounts/' + everyday, link('Corner Bakery')),
      shown('account shared', '/accounts/' + joint, button('Change shares')),
      shown('account by hand', '/accounts/' + savings, button(/^Undo import of/), {
        mock: ['tax-marks', 'interest-demo'],
      }),
      panel('account transaction', '/accounts/' + savings, ['Add transaction'], field('Amount')),
      panel('account balance', '/accounts/' + savings, ['Set balance'], button('Save')),
      panel('account edit', '/accounts/' + savings, ['Edit account'], field('Kind')),
      panel('account logo', '/accounts/' + savings, ['Choose logo'], text('Own picture')),
      panel('account interest', '/accounts/' + savings, ['Add rate'], field(/^Interest rate/)),
      panel('account project', '/accounts/' + everyday, [/^Add to project/], field('Project')),
      panel('account tax mark', '/accounts/' + everyday, [/^Mark for taxes/], field('Tax year')),
      panel('account shares', '/accounts/' + joint, ['Change shares'], button('Save')),
      question('account add to household', '/accounts/' + everyday, ['Add to Home'], button('Add account')),
      question('account take back', '/accounts/' + joint, ['Take back'], button('Take back')),
      question(
        'account undo import',
        '/accounts/' + savings,
        [/^Undo import of/],
        button('Undo import'),
        own,
      ),
      question('account remove', '/accounts/' + savings, ['Delete account'], button('Delete account')),
    ],
  },
]
