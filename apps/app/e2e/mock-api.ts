// SPDX-License-Identifier: Elastic-2.0

// A small stand-in for the Cashflut API, for the browser tests. It answers the calls of the web app
// and keeps the changes in memory. It is not a server.
// `POST /__mock/<action>` changes the data: reset, german, empty, no-household, invitation, limit, ending,
// fail, new-transaction, suggest, no-model, sparse, balance-waiting, balance-failed,
// ask-on, depots, depot-old, no-application, connected-picture, broken-logo, tax-kind, no-sentence, limited and failed. `GET /__mock/sent` returns the body of the last writing request.
import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import { deflateSync, crc32 } from 'node:zlib'
import { sameAmount } from '../app/utils/amount.ts'
import { matches, rulesPicture, sorted } from './mock-rules.ts'
import { amountChange } from '../app/utils/overview.ts'
import { monthDays, nextDay } from '../app/utils/period.ts'
import type { Schemas } from '../../../packages/api-client/src/index.ts'
import {
  accounts,
  mailMode,
  displayName,
  resetAccount,
  setProvider,
  signedIn,
  trusted,
} from './mock-accounts.ts'
import {
  alex,
  sam,
  brokenLogo,
  answeredQuestion,
  categoryId,
  demoLogo,
  depotAccounts,
  householdSpace,
  id,
  netWorthOf,
  forecastOf,
  german,
  personalSpace,
  portfolios,
  positions,
  seed,
  statisticsOf,
  reportExamples,
  reportStatistics,
  reportList,
  type State,
} from './data.ts'

const port = Number(process.env.E2E_API_PORT ?? 0)
const appOrigin = process.env.E2E_APP_ORIGIN ?? ''
const self = `http://127.0.0.1:${port}`

/** The logo of a bank in the list: only two banks have one, and one of them is broken. */
function logoOf(name: unknown): { logo_id?: string } {
  if (name === 'Demo Bank') return { logo_id: demoLogo }
  return name === 'Sample Savings Bank' ? { logo_id: brokenLogo } : {}
}

/** An invented logo: a wide PNG with a dark block and a bar on a transparent ground. */
function drawLogo(): Buffer {
  const [width, height] = [240, 96]
  const rows = Buffer.alloc((width * 4 + 1) * height)
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const block = x >= 8 && x < 80 && y >= 12 && y < 84
      const bar = x >= 96 && x < 232 && y >= 36 && y < 60
      if (block || bar) rows.set([30, 60, block ? 120 : 40, 255], y * (width * 4 + 1) + 1 + x * 4)
    }
  }
  const chunk = (type: string, data: Buffer) => {
    const typed = Buffer.concat([Buffer.from(type), data])
    const [length, sum] = [Buffer.alloc(4), Buffer.alloc(4)]
    length.writeUInt32BE(data.length)
    sum.writeUInt32BE(crc32(typed))
    return Buffer.concat([length, typed, sum])
  }
  const header = Buffer.alloc(13)
  header.writeUInt32BE(width, 0)
  header.writeUInt32BE(height, 4)
  header.set([8, 6, 0, 0, 0], 8)
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('IDAT', deflateSync(rows)),
    chunk('IEND', Buffer.alloc(0)),
  ])
}
const logo = drawLogo()

// A deterministic permutation keeps the virtual window independent of provider order.
const germanBanks: Schemas['Bank'][] = [
  ...Array.from({ length: 2200 }, (_, index) => ({
    name: 'Regionalbank ' + String((index * 37) % 2200).padStart(4, '0'),
    country: 'DE',
  })),
  ...[
    'Demo Bank',
    'Sample Savings Bank',
    'Stub Bank',
    'Sparbank München',
    'Muenchen Nord',
    'München West',
    'Munchen Ost',
    'München Mitte',
    'München Süd',
  ].map((name) => ({ name, country: 'DE', ...logoOf(name) })),
  { name: 'München Stadtbank', country: 'DE', bic: 'STDTDEMM' },
]

const defaults = (): Schemas['AccountArrangements'] => ({
  revision: 0,
  selected: 'kind',
  sort: 'name',
  arrangements: [],
})
let layouts = defaults()
let counting: Schemas['HouseholdCounting']['mode'] = 'share'
let settings: Schemas['OverviewSettings'] = { horizon: 'month_end', choices: [] }
let personalGroups: Schemas['RecipientGroup'][] = []
let dismissedIncome: Schemas['RecurringRow'][] = []
let receipts: Schemas['RecurringRow'][] = []
let reports = false
let state: State = seed(Date.now())
let claim: { household: NonNullable<State['household']>; invitation: string; target: string } | undefined
let otherApproval: string | undefined
let counter = 5000
let sent: unknown = null
/** While set, the next syncs answer that the limit is reached. */
let limited: string | null = null
/** While true, the list of accounts fails. */
let failing = false
/** While true, the forecast has too little history. */
let short = false
/** Saving a rule sorts the transactions again. Most tests keep the categories of the seed. */
let resort = false
let answers: 'sentence' | 'no-sentence' | 'limited' | 'failed' = 'sentence'
const streams = new Set<ServerResponse>()

function publish() {
  for (const stream of streams) stream.write('event: accounts\ndata: {}\n\n')
}

function send(response: ServerResponse, status: number, body?: unknown) {
  if (body === undefined) {
    response.writeHead(status).end()
    return
  }
  const type = status >= 400 ? 'application/problem+json' : 'application/json'
  response.writeHead(status, { 'Content-Type': type }).end(JSON.stringify(body))
}

const problem = (response: ServerResponse, status: number, code: string, extra: object = {}) =>
  send(response, status, { title: code, status, code, ...extra })

async function read(request: IncomingMessage): Promise<Record<string, unknown>> {
  let text = ''
  for await (const chunk of request) text += chunk
  // An upload is a multipart body: each of its fields is kept as the text it was sent as.
  if (request.headers['content-type']?.startsWith('multipart/form-data')) {
    const fields = text.matchAll(
      /name="(\w+)"(?:; filename="[^"]*")?\r\n(?:[^\r\n]+\r\n)*\r\n([\s\S]*?)\r\n--/g,
    )
    return Object.fromEntries([...fields].map((match) => [match[1], match[2]]))
  }
  return text ? (JSON.parse(text) as Record<string, unknown>) : {}
}

const today = () => new Date().toISOString().slice(0, 10)
const before = (day: string) => new Date(Date.parse(day) - 86400000).toISOString().slice(0, 10)

/** The days of a named period. A salary comes on the 28th and pays for the month after it. */
function daysOf(month: string) {
  if (settings.horizon !== 'salary') return monthDays(month)
  return { from: `${before(`${month}-01`).slice(0, 7)}-28`, to: before(`${month}-28`) }
}

function periodOf(chosen: string | null): Schemas['ReportPeriod'] {
  const calendar = today().slice(0, 7)
  const running = today() > daysOf(calendar).to ? nextDay(monthDays(calendar).to).slice(0, 7) : calendar
  const month = chosen && chosen < running ? chosen : running
  const days = daysOf(month)
  return {
    kind: settings.horizon === 'salary' ? 'salary' : 'month',
    month,
    running_month: running,
    ...days,
    fallback: false,
    late: false,
    ...(month === running
      ? { days_left: Math.round((Date.parse(nextDay(days.to)) - Date.parse(today())) / 86400000) }
      : {}),
  }
}

/** The saved income as the panel of the period offers it. */
function salaries(): Schemas['SalaryChoice'][] {
  const kept = settings
  settings = { ...kept, horizon: 'salary' }
  const { from, to } = periodOf(null)
  settings = kept
  return receipts
    .filter((row) => !row.estimate)
    .map((row) => ({
      id: row.id,
      name: row.name,
      currency: 'EUR',
      amount: row.amount,
      received_on: from,
      from,
      to,
    }))
}

/** What is still to come in the demo data. */
function openPayments(account_id: string, due: string) {
  return [
    { kind: 'income', name: 'Refund', amount: '65.00' },
    { kind: 'payment', name: 'Rent', amount: '-450.00' },
    { kind: 'payment', name: 'Electricity', amount: '-84.00' },
    { kind: 'saving', name: 'Fund', amount: '-50.00' },
  ].map((line, index) => ({ ...line, account_id, target_id: id(410 + index), currency: 'EUR', due }))
}

/** The preview of a CSV file: the date format is left for the person to choose. */
function previewOf(body: Record<string, unknown>) {
  const chosen = JSON.parse(String(body.mapping ?? '{}')) as Record<string, string>
  const complete = !!chosen.date_format
  const row = (number: number, name: string, amount: string) => ({
    row: number,
    booking_date: today(),
    value_date: null,
    amount,
    currency: 'EUR',
    counterparty_name: name,
    counterparty_iban: '',
    purpose: '',
  })
  return {
    format: 'csv',
    columns: ['Day', 'Payee', 'Amount'],
    mapping: {
      header_line: 1,
      delimiter: ';',
      decimal_separator: ',',
      booking_date: 'Day',
      counterparty_name: 'Payee',
      amount: 'Amount',
      ...chosen,
    },
    mapping_complete: complete,
    counts: complete
      ? { new: 2, known: 0, doubtful: 1, unreadable: 1 }
      : { new: 0, known: 0, doubtful: 0, unreadable: 0 },
    sample: complete ? [row(2, 'Book Shop', '-12.50'), row(3, 'Tea House', '-4.00')] : [],
    doubtful: complete
      ? [
          {
            row: row(4, 'BAKERY CORNER', '-8.40'),
            stored: {
              id: id(1000),
              booking_date: today(),
              amount: '-8.40',
              currency: 'EUR',
              counterparty_name: 'Corner Bakery',
              purpose: 'Bread and rolls',
              source: 'bank',
            },
          },
        ]
      : [],
    unreadable: complete ? [{ line: 5, field: 'amount' }] : [],
    digest: 'digest-1',
  }
}

function recipientPayments(name: string, view: string, days: { from: string; to: string }) {
  const payments = state.transactions.filter(
    (t) =>
      t.counterparty_name === name &&
      t.booking_date >= days.from &&
      t.booking_date <= days.to &&
      t.currency === 'EUR' &&
      t.amount.startsWith('-') &&
      state.accounts.some(
        (a) =>
          a.id === t.account_id &&
          a.enabled !== false &&
          (view === 'person' || a.space.id === householdSpace.id),
      ),
  )
  const decimal = (n: bigint) => '-' + n / 100n + '.' + String(n % 100n).padStart(2, '0')
  let total = 0n
  const items = payments.map((transaction) => {
    const [whole, fraction = ''] = transaction.amount.slice(1).split('.')
    const cents = BigInt(whole + fraction.padEnd(2, '0').slice(0, 2))
    // Alex owns half of the joint demo account. Round each share separately.
    const counted =
      view === 'person' && transaction.space_id === householdSpace.id ? (cents + 1n) / 2n : cents
    total += counted
    return { transaction, counted_amount: decimal(counted) }
  })
  return { items, total: decimal(total) }
}

const page = <T>(items: T[]) => ({ items, next_cursor: null })

function me() {
  const household = state.household && { id: state.household.id, name: state.household.name }
  return {
    id: alex.user_id,
    email: alex.email,
    name: displayName(),
    deletion_mail: mailMode(),
    personal_space_id: personalSpace.id,
    household,
  }
}

/** A rough sum: the real rules are tested in the server. */
function summaryOf(scope: string) {
  const counted = state.contracts.filter(
    (entry) => !entry.ended && (scope === 'person' || entry.space_id === householdSpace.id),
  )
  const amount = (entry: Schemas['Contract']) => (scope === 'person' ? entry.my_amount : entry.amount)
  const year = counted.reduce((sum, entry) => {
    const times =
      entry.interval === 'custom'
        ? (entry.interval_unit === 'week' ? 52 : 12) / (entry.interval_count ?? 1)
        : { monthly: 12, quarterly: 4, yearly: 1 }[entry.interval]
    return sum + Math.round(Number(amount(entry)) * 100) * times
  }, 0)
  const end = new Date()
  const until = new Date(Date.UTC(end.getUTCFullYear(), end.getUTCMonth() + 1, 0)).toISOString().slice(0, 10)
  const expected = counted
    .filter((entry) => entry.next_due_on <= until)
    .map((entry) => ({
      contract_id: entry.id,
      name: entry.name,
      due_on: entry.next_due_on,
      amount: amount(entry),
      currency: entry.currency,
      saving: entry.saving,
    }))
  const cents = (value: number) => (value / 100).toFixed(2)
  const total = expected.reduce((sum, entry) => sum + Math.round(Number(entry.amount) * 100), 0)
  return {
    until,
    totals: counted.length
      ? [
          {
            currency: 'EUR',
            fixed_per_month: cents(Math.round(year / 12)),
            fixed_per_year: cents(year),
            saving_per_month: '0.00',
            saving_per_year: '0.00',
            expected: cents(total),
          },
        ]
      : [],
    expected,
  }
}

function contractOf(body: Record<string, unknown>, contractId: string): Schemas['Contract'] {
  const account = state.accounts.find((entry) => entry.id === body.account_id)!
  return {
    ...(body as unknown as Schemas['ContractInput']),
    id: contractId,
    space_id: account.space.id,
    my_amount: String(body.amount),
    last_charge_on: null,
    cancel_by: null,
    ended: false,
  } as Schemas['Contract']
}

const emptyProject = {
  space_id: personalSpace.id,
  budget: null,
  closed_at: null,
  transactions: 0,
  spent: [],
}

/** A project with what the transactions in it add up to, each counted in full. */
function projectOf(project: Schemas['Project']): Schemas['Project'] {
  const held = state.transactions.filter((entry) => entry.project_ids.includes(project.id))
  const cents = held.reduce((sum, entry) => sum - Math.round(Number(entry.amount) * 100), 0)
  const left = project.budget ? Math.round(Number(project.budget.amount) * 100) - cents : null
  return {
    ...project,
    transactions: held.length,
    spent: held.length > 0 ? [{ currency: 'EUR', amount: (cents / 100).toFixed(2) }] : [],
    budget_left: left === null ? null : (left / 100).toFixed(2),
  }
}

/** Puts a transaction into a project, out of the other one of its space, or takes it out. */
function move(entry: Schemas['Transaction'], project: Schemas['Project'], add: boolean) {
  const others = entry.project_ids.filter(
    (other) => state.projects.find((item) => item.id === other)?.space_id !== project.space_id,
  )
  entry.project_ids = add
    ? [...others, project.id]
    : entry.project_ids.filter((other) => other !== project.id)
}

/** Gives the accounts and the household their German names. `reset` brings the English ones back. */
function translateNames() {
  const named = (name: string) => german[name] ?? name
  if (state.household) state.household.name = named(state.household.name)
  // The space is copied: the accounts share the constant of data.ts, which `reset` reads again.
  for (const account of state.accounts) {
    account.name = named(account.name)
    account.space = { ...account.space, name: named(account.space.name) }
  }
  for (const entry of [...state.transactions, ...state.pending]) {
    entry.account_name = named(entry.account_name)
  }
}

/** A mark with the kind `other` on a booked transaction, with a receipt when `receipt`. */
function seedTaxMark(booked: Schemas['Transaction'], receipt: boolean) {
  const mark: Schemas['TaxMark'] = {
    id: id(counter++),
    transaction_id: booked.id,
    transaction_visible: true,
    booking_date: booked.booking_date,
    amount: booked.amount,
    currency: booked.currency,
    counterparty_name: booked.counterparty_name,
    account_name: booked.account_name,
    purpose: booked.purpose,
    kind_key: 'other',
    kind_id: null,
    kind_name: null,
    note: '',
    tax_year: null,
    year: Number(booked.booking_date.slice(0, 4)),
    receipts: receipt
      ? [
          {
            id: id(counter++),
            name: 'receipt.pdf',
            content_type: 'application/pdf',
            size_bytes: 2048,
            created_at: new Date().toISOString(),
          },
        ]
      : [],
  }
  state.taxMarks.push(mark)
  booked.tax_mark_id = mark.id
}

/**
 * Three marks, so that each deletion has its own count: a manual and an imported transaction of the
 * savings account, and one of another account.
 */
function seedTaxMarks() {
  const savings = state.accounts.find((entry) => entry.id === id(102))!
  const other = state.transactions.find((entry) => entry.account_id !== savings.id)!
  const own = (name: string, source: 'manual' | 'import') => {
    const booked: Schemas['Transaction'] = {
      ...other,
      id: id(counter++),
      account_id: savings.id,
      account_name: savings.name,
      space_id: savings.space.id,
      counterparty_name: name,
      source,
      tax_mark_id: null,
    }
    state.transactions.unshift(booked)
    return booked
  }
  seedTaxMark(own('Desk Shop', 'manual'), true)
  seedTaxMark(own('Paper Mill', 'import'), false)
  seedTaxMark(other, false)
  state.imports.unshift({
    id: id(counter++),
    account_id: savings.id,
    created_at: new Date().toISOString(),
    format: 'csv',
    inserted: 1,
    first_date: today(),
    last_date: today(),
  })
}

function act(action: string) {
  if (action === 'portfolio-cash') {
    const cash = depotAccounts(Date.now()).find((a) => a.id === id(113))!
    cash.institution = { name: 'Scalable Capital', country: 'DE' }
    cash.valuation = {
      source: 'depot',
      availability: 'available',
      linked: true,
      as_of: today(),
      fetched_at: new Date().toISOString(),
      broker_read_at: null,
      quoted_at: null,
      stale_reasons: [],
    }
    state.accounts.push(cash)
  }
  if (action === 'book-cinema') {
    const payment = state.pending.shift()!
    state.transactions.unshift({
      ...state.transactions[0]!,
      ...payment,
      booking_date: payment.date,
      category_id: null,
      category_source: null,
      id: id(3000),
    })
  }
  if (action === 'tax-marks') seedTaxMarks()
  if (action === 'tax-kind') {
    state.taxKinds.push({ id: id(counter++), name: 'Further training', created_at: new Date().toISOString() })
  }
  if (action === 'empty-unit' || action === 'booking-unit') {
    const account = state.accounts[2]!
    account.connected = false
    account.currency_defaulted = action === 'empty-unit'
    account.balance = null
    account.my_balance = null
    account.balances = [{ currency: 'EUR', balance: null, my_balance: null }]
    if (account.currency_defaulted)
      state.transactions = state.transactions.filter((t) => t.account_id !== account.id)
  }
  if (action === 'mixed') {
    const account = state.accounts[2]!
    account.connected = false
    account.currency = 'XXX'
    account.balance = null
    account.my_balance = null
    account.balances.push({
      currency: 'USD',
      balance: { amount: '40.00', as_of: '2026-01-02' },
      my_balance: '20.00',
    })
  }
  if (action === 'german') translateNames()
  if (action === 'sparse') {
    // The bank sends no name and no purpose, leaves the kind open and gives no balance.
    const account = state.accounts[0]!
    Object.assign(account, { kind_confirmation_needed: true, bank_name: 'Demo Bank, Current account' })
    Object.assign(account, { bank_kind: 'current', kind_overridden: false, balance: null, my_balance: null })
    account.balances = [
      { currency: 'EUR', balance: null, my_balance: null, state: 'missing', entry_allowed: true },
    ]
    const bare = { counterparty_name: '', purpose: '', category_id: null, category_source: null }
    const own = state.transactions.filter((entry) => entry.account_id === account.id)
    Object.assign(own[0]!, bare, { title_key: 'expense' })
    Object.assign(own[1]!, bare, { title_key: 'income', amount: '0.31' })
    Object.assign(own[2]!, bare, { title: 'Refund for a ticket', purpose: 'Refund for a ticket' })
    Object.assign(state.pending[0]!, { counterparty_name: '', purpose: '', title_key: 'card_payment' })
  }
  if (action === 'balance-waiting' || action === 'balance-failed') {
    const account = state.accounts[0]!
    account.balance = null
    account.balances = [
      {
        currency: 'EUR',
        balance: null,
        my_balance: null,
        state: action === 'balance-failed' ? 'failed' : 'waiting',
        entry_allowed: false,
      },
    ]
  }
  if (action === 'no-files') state.files = false
  if (action === 'no-application') state.applications = []
  if (action === 'connected-picture') state.accounts[0]!.picture_id = id(counter++)
  if (action === 'broken-logo') state.accounts[1]!.logo_id = brokenLogo
  // The contract with the document is paid from the savings account, whose page offers its deletion.
  if (action === 'savings-contract') {
    state.contracts.find((entry) => entry.id === id(400))!.account_id = id(102)
  }
  if (action === 'interest-demo') {
    state.interestSuggestions[id(102)] = {
      rate: '2',
      payout: 'monthly',
      valid_from: '2026-01-01',
      payments: 3,
    }
    const shared = state.accounts.find((entry) => entry.id === id(104))
    if (shared) {
      shared.kind = 'savings'
      shared.balance = { amount: '10000.00', as_of: today() }
      shared.my_balance = '5000.00'
      shared.balances = [{ currency: 'EUR', balance: shared.balance, my_balance: '5000.00' }]
      state.interestTerms[id(104)] = [
        {
          id: id(950),
          valid_from: '2026-01-01',
          rate: '2.5',
          payout: 'monthly',
          ends_on: null,
          amount_limit: null,
          base_rate: null,
        },
      ]
    }
    state.forecastInterest = true
    const holidayGoal = state.goals.find((entry) => entry.id === id(700))
    if (holidayGoal) holidayGoal.interest = '99.59'
  }
  if (action === 'report-demo' || action === 'report-carry' || action === 'counting-demo') {
    reports = true
    translateNames()
    reportExamples(state, Date.now(), action === 'report-carry')
    if (action === 'counting-demo') {
      const joint = state.accounts.find((a) => a.id === id(103))!
      joint.iban = 'DE02120300000000202051'
      const shared = state.contracts.find((c) => c.id === id(401))!
      state.contracts.push({
        ...shared,
        id: id(812),
        name: 'Rundfunkbeitrag',
        interval: 'quarterly',
        amount: '60.00',
        my_amount: '30.00',
      })
      state.contracts.push({
        ...shared,
        id: id(813),
        name: joint.name,
        space_id: personalSpace.id,
        account_id: id(101),
        // The recurring report recognizes the destination from the assigned booking.
        counterparty_iban: '',
        amount: '800.00',
        my_amount: '800.00',
      })
    }
    layouts = {
      revision: 1,
      sort: 'manual',
      selected: id(800),
      arrangements: [
        {
          id: id(800),
          name: 'Meine Konten',
          unsorted: [],
          groups: [
            { id: id(801), name: 'Sparen und Anlegen', accounts: [107, 102, 105, 108].map(id) },
            { id: id(802), name: 'Alltag und Kredit', accounts: [101, 103, 104, 106].map(id) },
          ],
        },
      ],
    }
  }
  if (action === 'euro-demo') {
    const source = state.transactions.find((t) => t.counterparty_name === 'Corner Bakery')!
    state.transactions.unshift({
      ...source,
      id: id(counter++),
      counterparty_name: 'Demo Market',
      amount: '-45.00',
      currency: 'USD',
      booking_date: today(),
    })
    const account = state.accounts[0]!
    Object.assign(account.balances[0]!, {
      currency: 'USD',
      balance: { amount: '125', amount_eur: '100.00', as_of: today() },
    })
  }
  if (action === 'quote') {
    const row = state.transactions.find((t) => t.counterparty_name === 'Demo Market')!
    Object.assign(row, { amount_eur: '-36.00' })
  }
  if (action === 'overview-demo') {
    for (const entry of state.transactions) {
      const category =
        entry.counterparty_name === 'Corner Bakery'
          ? 3
          : entry.counterparty_name === 'Example Employer'
            ? 1
            : undefined
      if (category) {
        entry.category_id = categoryId(entry.space_id, category)
        entry.category_source = 'manual'
      }
    }
  }
  if (action === 'reset') {
    counting = 'share'
    claim = undefined
    resetAccount()
    layouts = defaults()
    settings = { horizon: 'month_end', choices: [] }
    personalGroups = []
    dismissedIncome = []
    receipts = []
    reports = false
    otherApproval = undefined
    state = seed(Date.now())
    limited = null
    failing = false
    short = false
    resort = false
    sent = null
    answers = 'sentence'
  }
  if (action === 'paid-up' || action === 'expired') {
    Object.assign(state.contracts[0]!, {
      last_charge_on: '2026-12-15',
      ends_on: '2026-12-31',
      next_due_on: '2027-01-15',
      renewal_months: null,
      ended: action === 'expired',
    })
  }
  if (action === 'recurring-order') {
    const base = state.contracts[0]!
    state.contracts = [
      { ...base, name: 'Rent', next_due_on: '2027-01-09' },
      { ...base, id: id(403), name: 'Annual', interval: 'yearly', next_due_on: '2027-01-01' },
      { ...base, id: id(404), name: 'Dues', interval: 'quarterly', next_due_on: '2027-01-01' },
      ...state.contracts.slice(1),
    ]
  }
  if (action === 'short-history') {
    short = true
    receipts = [
      {
        id: id(counter++),
        name: 'New salary',
        charges: 3,
        account_id: state.accounts[0]!.id,
        account: state.accounts[0]!.name,
        category: '',
        currency: 'EUR',
        amount: '1000.00',
        full_amount: '1000.00',
        monthly: '1000.00',
        interval: 'monthly',
        next_due_on: today(),
        estimate: true,
        saving: false,
        counterparty_name: 'Employer',
        counterparty_iban: '',
      },
    ]
  }
  if (action === 'household-picture') {
    for (const a of state.accounts.filter((a) => a.space.id === householdSpace.id)) {
      a.shares.forEach((share, i) => (share.percent = i ? '40.00' : '60.00'))
      a.my_share_percent = '60.00'
      a.unassigned_percent = '0'
    }
  }
  if (action === 'rules-picture') {
    rulesPicture(state)
    resort = true
  }
  if (action === 'contracts-picture') {
    act('short-history')
    act('mixed-income')
    const now = new Date()
    for (const contract of state.contracts.filter((c) => !c.ended)) {
      for (let month = 1; month <= 3; month++) {
        const booking_date = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - month, 1))
          .toISOString()
          .slice(0, 10)
        if (month === 1) contract.last_charge_on = booking_date
        state.transactions.push({
          ...state.transactions[0]!,
          id: id(counter++),
          account_id: contract.account_id,
          space_id: contract.space_id,
          booking_date,
          amount: '-' + contract.amount,
          recurring_link: {
            income: false,
            target_id: contract.id,
            name: contract.name,
            explicit: true,
            active: true,
            due_on: booking_date,
          },
        })
      }
    }
    receipts.push(...receipts.map((row) => ({ ...row, id: id(counter++), estimate: false, name: 'Salary' })))
    const cost = state.suggestions.pop()!
    state.rejections.push({ ...cost, suggestion: cost })
    dismissedIncome = [
      { ...receipts[0]!, id: id(counter++), name: 'Earlier salary', counterparty_name: 'Earlier employer' },
    ]
  }
  if (action === 'joint-only' || action === 'mixed-income') {
    const joint = {
      ...receipts[0]!,
      id: id(counter++),
      name: 'Joint rent',
      account_id: id(103),
      account: 'Joint account',
    }
    receipts = action === 'joint-only' ? [joint] : [...receipts, joint]
  }
  if (action === 'contributions') counting = 'contributions'
  if (action === 'salary') {
    const account = state.accounts[0]!
    receipts = [
      {
        id: id(753),
        account_id: account.id,
        account: account.name,
        category: '',
        name: 'Example Employer',
        currency: 'EUR',
        amount: '2900.00',
        monthly: '2900.00',
        full_amount: '2900.00',
        interval: 'monthly',
        next_due_on: nextDay(daysOf(today().slice(0, 7)).to),
        estimate: false,
        saving: false,
        counterparty_name: 'Example Employer',
        counterparty_iban: '',
      },
    ]
  }
  if (action === 'by-salary') settings = { horizon: 'salary', salary_income_id: id(753), choices: [] }
  if (action === 'shared-income') {
    const account = state.accounts.find((a) => a.id === id(103))!
    const income: Schemas['RecurringRow'] = {
      id: id(751),
      account_id: account.id,
      account: account.name,
      category: '',
      name: 'Shared income',
      currency: 'EUR',
      amount: '50.00',
      monthly: '50.00',
      full_amount: '100.00',
      interval: 'monthly',
      next_due_on: today(),
      estimate: false,
      saving: false,
      counterparty_name: 'Employer',
      counterparty_iban: '',
    }
    const settled = { ...income, id: id(752), name: 'Settled income' }
    receipts = [income, settled]
    state.transactions[1]!.recurring_link = {
      income: true,
      target_id: settled.id,
      name: settled.name,
      explicit: true,
      active: true,
      due_on: today(),
    }
  }
  if (action === 'empty') {
    state = { ...state, accounts: [], transactions: [], pending: [], applications: [], connections: [] }
    Object.assign(state, { contracts: [], suggestions: [], rejections: [], budgets: [], goals: [] })
    state.projects = []
  }
  if (action === 'allocated-entry') {
    const person = state.household?.people?.[0]
    const account = state.accounts.find((a) => a.id === id(103))
    if (person && account) {
      account.person_shares = [{ person_id: person.id, percent: '20.00' }]
      account.unassigned_percent = '0.00'
    }
  }
  if (action === 'claim-recipient' && claim) {
    const invitation = state.invitations.find((i) => i.id === claim?.invitation)!
    state.received = [
      {
        id: invitation.id,
        household_id: claim.household.id,
        household_name: claim.household.name,
        invited_by_name: alex.name,
        invited_by_email: alex.email,
        expires_at: invitation.expires_at,
      },
    ]
    state.household = null
  }
  if (action === 'no-household') {
    state.household = null
    state.accounts = state.accounts.filter((account) => account.space.kind === 'personal')
    state.contracts = state.contracts.filter((entry) => entry.space_id === personalSpace.id)
    state.budgets = state.budgets.filter((entry) => entry.space_id === personalSpace.id)
    state.goals = state.goals.filter((entry) => entry.space_id === personalSpace.id)
    state.projects = state.projects.filter((entry) => entry.space_id === personalSpace.id)
  }
  if (action === 'invitation') {
    state.received = [
      {
        id: id(60),
        household_id: id(61),
        household_name: 'Flat share',
        invited_by_name: 'Robin',
        invited_by_email: 'robin@example.com',
        expires_at: new Date(Date.now() + 14 * 86_400_000).toISOString(),
      },
    ]
  }
  if (action === 'limit') limited = new Date(Date.now() + 3 * 3_600_000).toISOString()
  if (action === 'accesses') {
    const first = state.applications[0]!
    first.name = 'Privat'
    state.applications.push({ ...first, name: 'Haushalt', id: id(41), application_id: id(42) })
    state.connections[0]!.bank_application_id = first.id
    state.connections[1]!.bank_application_id = id(41)
    const [current, joint] = state.accounts.filter((a) => a.connected)
    Object.assign(current!, { name: 'Girokonto', connection_id: id(50) })
    Object.assign(joint!, { name: 'Gemeinschaftskonto', connection_id: id(51) })
    state.accounts.push({ ...current!, name: 'Rücklagen', id: id(180), enabled: false, iban: null })
  }
  if (action === 'ending') {
    state.connections[0]!.consent_expires_at = new Date(Date.now() + 10 * 86_400_000).toISOString()
  }
  if (action === 'depots') state.accounts.push(...depotAccounts(Date.now()))
  // The next read of every connection was refused, so the values of yesterday stand.
  if (action === 'depot-old') {
    for (const connection of state.depots) {
      connection.error_code = 'provider_rate_limited'
      connection.retry_at = new Date(Date.now() + 3_600_000).toISOString()
      for (const link of connection.links) link.failed = true
    }
    for (const { valuation } of state.accounts) {
      if (!valuation) continue
      valuation.availability = 'stale'
      valuation.stale_reasons = ['read_failed', 'quote_old']
    }
  }
  if (action === 'fail') failing = true
  if (action === 'recover') failing = false
  if (action === 'split-day') {
    state.transactions[50]!.currency = 'USD'
    Object.assign(state.transactions[50]!, { amount_eur: '-4.00' })
    for (const row of state.transactions.slice(49, 51)) {
      row.booking_date = state.transactions[49]!.booking_date
      row.amount = '-5.00'
    }
  }
  if (action === 'suggest') {
    // Two unsorted payments of the bakery get a suggestion.
    const open = state.transactions.filter((entry) => entry.counterparty_name === 'Corner Bakery')
    for (const entry of open.slice(0, 2)) {
      entry.suggestion = { category_id: categoryId(entry.space_id, 3), source: 'ai' }
    }
  }
  if (action === 'other-member') {
    const home = state.ai.spaces.find((s) => s.space_id === householdSpace.id)!
    if (home.confirmed && home.automation_confirmed) otherApproval = home.revision
    Object.assign(home, { confirmed: false, automation_confirmed: false })
  }
  if (action === 'member-approves') {
    const home = state.ai.spaces.find((s) => s.space_id === householdSpace.id)!
    if (home.confirmed) Object.assign(home, { pending: false, enabled: true, automation_pending: false })
  }
  if (action === 'operator-model') {
    state.ai.spaces.forEach((space, index) =>
      Object.assign(space, {
        source: 'operator',
        auto_apply: true,
        auto_apply_threshold: 95,
        destination: 'https://ai.example.com/v1',
        revision: id(810 + index),
        provider: 'openai',
        model: state.ai.model,
        allow_operator: true,
        allow_own: true,
        confirmed: index === 0,
        pending: index !== 0,
        enabled: index === 0,
      }),
    )
  }
  if (action === 'own-models' || action === 'both-models') {
    Object.assign(state.ai, { available: false, model: null, daily_tokens: null, tokens_used: 0 })
    state.ai.spaces.forEach((s, index) =>
      Object.assign(s, {
        source: 'own',
        revision: id(800 + index),
        provider: 'openai',
        destination: 'https://ai.example.com/v1',
        model: 'small',
        supplier_id: alex.user_id,
        has_key: true,
        allow_own: true,
        allow_operator: false,
        confirmed: true,
        pending: index === 1 && action === 'own-models',
        enabled: index === 0 || action === 'both-models',
        tokens_used: 100,
      }),
    )
  }
  if (action === 'unreadable-key') {
    act('own-models')
    Object.assign(state.ai.spaces[0]!, { source: 'none', enabled: false, confirmed: false, pending: true })
  }
  if (action === 'no-model') {
    Object.assign(state.ai, { available: false, model: null, daily_tokens: null, tokens_used: 0 })
    // A switch that stayed on can still be switched off.
    state.ai.spaces[0]!.enabled = true
  }
  // The person allowed the model. The answers of `no-sentence`, `limited` and `failed` differ.
  if (action === 'ask-on') state.ai.spaces[0]!.enabled = true
  if (action === 'no-sentence' || action === 'limited' || action === 'failed') {
    state.ai.spaces[0]!.enabled = true
    answers = action
  }
  if (action === 'new-transaction') {
    state.transactions.unshift({
      ...state.transactions[0]!,
      id: id(counter++),
      counterparty_name: 'Flower Stall',
    })
    publish()
  }
}

createServer(async (request, response) => {
  const url = new URL(request.url ?? '/', self)
  const path = url.pathname
  const method = request.method ?? 'GET'

  if (path === '/health') return send(response, 200, {})
  if (path === '/__mock/sent') return send(response, 200, sent)
  if (path === '/__mock/provider') {
    setProvider(url.search.slice(1))
    return send(response, 204)
  }
  if (path.startsWith('/__mock/')) {
    act(path.slice('/__mock/'.length))
    return send(response, 204)
  }

  if (path.startsWith('/v1/auth/')) return accounts(request, response, path.slice('/v1/auth'.length))
  if (!signedIn(request)) return problem(response, 401, 'unauthenticated')
  if (method !== 'GET' && !trusted(request)) return problem(response, 403, 'forbidden')

  const body = method === 'GET' ? {} : await read(request)
  if (method !== 'GET') sent = body
  const [, , resource, item, action, sub] = path.split('/')
  if (resource === 'spaces' && item && action === 'interest-tax-settings') {
    if (method === 'PUT') state.interestTax[item] = body as unknown as Schemas['InterestTaxSettings']
    return send(
      response,
      200,
      state.interestTax[item] ?? {
        enabled: false,
        rate: '26.375',
        annual_allowance: '1000',
        remaining_allowance: '1000',
        remaining_year: 2026,
      },
    )
  }

  if (resource === 'me') return send(response, 200, me())
  if (resource === 'events') {
    response.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' })
    response.write(': connected\n\n')
    streams.add(response)
    request.on('close', () => streams.delete(response))
    return
  }

  if (resource === 'push') {
    if (item === 'config') return send(response, 200, { public_key: 'AQIDBA' })
    if (item === 'settings') {
      if (method === 'PATCH') Object.assign(state.pushSettings, body)
      return send(response, 200, state.pushSettings)
    }
    if (method === 'DELETE') return send(response, 204)
    return send(response, 201, { id: id(70) })
  }

  if (resource === 'households') {
    if (!item) {
      if (state.household) return problem(response, 409, 'household_exists')
      state.household = { id: id(counter++), name: String(body.name), members: [alex] }
      state.invitations = []
      return send(response, 201, state.household)
    }
    if (!state.household || item !== state.household.id) return problem(response, 404, 'not_found')
    if (action === 'shares') {
      for (const row of body.accounts as Schemas['AccountSplit'][]) {
        const account = state.accounts.find((a) => a.id === row.account_id)!
        account.shares = state.household.members.map((m) => ({
          ...m,
          percent: row.shares.find((s) => s.user_id === m.user_id)!.percent,
        }))
        account.person_shares = row.person_shares
        account.my_share_percent = account.shares.find((s) => s.user_id === alex.user_id)!.percent
        account.unassigned_percent = '0'
      }
      return send(response, 204)
    }
    if (action === 'comparison')
      return send(
        response,
        200,
        [
          ...state.household.members.map((m) => ({ user_id: m.user_id })),
          ...(state.household.people ?? []).map((p) => ({ person_id: p.id })),
        ].map((p, index, rows) => ({
          ...p,
          difference: index === 0 ? '200' : '100',
          total_difference: index === 0 ? '400' : '200',
          shared_cost: String(rows.length * 400),
          total_shared_cost: String(rows.length * 800),
          balance: String((rows.length + 1) * 100),
          total_balance: String((rows.length + 1) * 200),
          currency: 'EUR',
          paid: index === 0 ? '600' : '500',
          cost: '400',
          total_paid: index === 0 ? '1200' : '1000',
          total_cost: '800',
        })),
      )
    if (action === 'people') {
      const people = (state.household.people ??= [])
      if (!sub) {
        const booking = state.transactions.find((t) => t.space_id === item && t.category_source === 'rule')
        if (booking) booking.counterparty_iban = 'DE89370400440532013000'
        if (!people.length)
          state.categories.push({
            id: categoryId(item, 10),
            space_id: item,
            parent_id: null,
            key: 'contributions',
            name: null,
            kind: 'transfer',
          })
        people.push({
          id: id(counter++),
          name: String(body.name),
          ibans: [],
          updated_at: new Date().toISOString(),
        })
      } else if (method === 'PUT') {
        const person = people.find((p) => p.id === sub)
        if (!person || body.updated_at !== person.updated_at) return problem(response, 400, 'invalid_request')
        Object.assign(person, body, { updated_at: new Date().toISOString() })
        const booking = state.transactions.find((t) => t.id === body.transaction_id)
        if (booking) {
          booking.matched_person_id = sub
          booking.contribution_conflict = true
        }
      } else state.household.people = people.filter((p) => p.id !== sub)
      return send(response, sub ? 200 : 201, state.household)
    }
    if (action === 'leave') {
      state.household = null
      state.accounts = state.accounts.filter((account) => account.managed_by.user_id === alex.user_id)
      for (const account of state.accounts) Object.assign(account, { space: personalSpace, shares: [] })
      return send(response, 204)
    }
    if (action === 'invitations') {
      if (method === 'GET') return send(response, 200, page(state.invitations))
      if (method === 'DELETE') {
        const invitation = state.invitations.find((entry) => entry.id === sub)
        if (invitation) invitation.state = 'withdrawn'
        return send(response, 204)
      }
      const invitation = {
        id: id(counter++),
        email: String(body.email),
        state: 'open' as const,
        invited_by_name: alex.name,
        expires_at: new Date(Date.now() + 14 * 86_400_000).toISOString(),
      }
      if (body.person_id)
        claim = { household: state.household, invitation: invitation.id, target: String(body.person_id) }
      state.invitations.unshift(invitation)
      return send(response, 201, invitation)
    }
    if (method === 'PATCH') state.household.name = String(body.name)
    return send(response, 200, state.household)
  }

  if (resource === 'invitations') {
    if (!item) return send(response, 200, page(state.received))
    const invitation = state.received.find((entry) => entry.id === item)
    if (!invitation) return problem(response, 404, 'not_found')
    if (action === 'accept') {
      if (state.household) return problem(response, 409, 'household_exists')
      if (claim && claim.invitation === item) {
        const { household, target } = claim
        const person = household.people?.find((p) => p.id === target)
        if (!person) return problem(response, 404, 'not_found')
        household.people = household.people?.filter((p) => p.id !== target) ?? []
        household.members.push({
          user_id: id(counter++),
          name: person.name,
          email: state.invitations.find((i) => i.id === item)!.email,
        })
        state.household = household
        claim = undefined
      } else
        state.household = { id: invitation.household_id, name: invitation.household_name, members: [alex] }
      state.invitations = []
    }
    state.received = state.received.filter((entry) => entry !== invitation)
    return action === 'accept' ? send(response, 200, state.household) : send(response, 204)
  }

  if (resource === 'account-arrangements') {
    if (method === 'PUT') {
      const value = body as Schemas['AccountArrangements']
      if (value.revision !== layouts.revision) return problem(response, 409, 'arrangement_conflict')
      layouts = { ...value, revision: value.revision + 1 }
    }
    return send(response, 200, layouts)
  }
  if (resource === 'household-counting') {
    if (method === 'PUT') {
      counting = (body as Schemas['HouseholdCounting']).mode
      return send(response, 204)
    }
    const demo = state.contracts.some((c) => c.id === id(813))
    return send(response, 200, {
      mode: counting,
      share: [
        {
          net_worth: '24845.68',
          household_fixed: demo ? '30' : '20',
          monthly: {
            currency: 'EUR',
            income: '0',
            fixed: demo ? '42.99' : '32.99',
            savings: '0',
            remaining: demo ? '-42.99' : '-32.99',
          },
        },
      ],
      contributions: [
        {
          net_worth: '24310',
          household_fixed: demo ? '1000' : '800',
          monthly: {
            currency: 'EUR',
            income: '0',
            fixed: demo ? '1012.99' : '812.99',
            savings: '0',
            remaining: demo ? '-1012.99' : '-812.99',
          },
        },
      ],
    })
  }
  if (resource === 'overview-settings') {
    settings = body as Schemas['OverviewSettings']
    return send(response, 204)
  }
  if (resource === 'income-rejections' && method === 'DELETE') {
    receipts.push(...dismissedIncome.filter((row) => row.id === item))
    dismissedIncome = dismissedIncome.filter((row) => row.id !== item)
    return send(response, 204)
  }
  if (resource === 'income-suggestions' && method === 'POST') {
    dismissedIncome.push(...receipts.filter((row) => row.id === item))
    receipts = receipts.filter((row) => row.id !== item)
    return send(response, 204)
  }
  if (resource === 'recurring-incomes') {
    if (method === 'DELETE') receipts = receipts.filter((row) => row.id !== item)
    else {
      const input = body as Schemas['IncomeInput']
      const row = {
        ...input,
        account: state.accounts.find((a) => a.id === input.account_id)?.name ?? '',
        full_amount: input.amount,
        monthly: input.amount,
        category: '',
        estimate: false,
        saving: false,
        id: item || id(counter++),
      }
      const booking = state.transactions.find((t) => t.id === input.transaction_id)
      if (booking)
        booking.recurring_link = {
          income: true,
          target_id: row.id,
          name: row.name,
          explicit: true,
          active: true,
          due_on: input.next_due_on,
        }
      receipts = [...receipts.filter((r) => r.id !== item && r.id !== input.suggestion_id), row]
    }
    return send(response, 204)
  }
  if (resource === 'recurring' || (resource === 'exports' && item === 'recurring')) {
    const q = url.searchParams
    const household = q.get('view') === 'household'
    const demo = state.contracts.some((c) => c.id === id(813))
    const paidUp = state.contracts.filter(
      (c) => !c.ended && c.ends_on && !c.renewal_months && c.next_due_on > c.ends_on,
    )
    const costs = state.contracts
      .filter(
        (c) =>
          !c.ended &&
          !paidUp.includes(c) &&
          (c.id !== id(813) || counting === 'contributions') &&
          (household
            ? c.space_id === householdSpace.id
            : counting !== 'contributions' || c.space_id !== householdSpace.id),
      )
      .map((c) => ({
        ...c,
        direction: 'cost',
        account: state.accounts.find((a) => a.id === c.account_id)?.name ?? '',
        category: '',
        estimate: false,
        full_amount: c.amount,
        starts_on: state.transactions.findLast((t) => t.recurring_link?.target_id === c.id)?.booking_date,
        amount: household ? c.amount : c.my_amount,
        household_destination_id: c.id === id(813) ? id(103) : undefined,
        monthly: c.id === id(812) ? (household ? '20.00' : '10.00') : household ? c.amount : c.my_amount,
      }))
    const joint = state.accounts.find((a) => a.space.id === householdSpace.id)
    const dues =
      reports && joint && (household || counting === 'contributions')
        ? [
            {
              id: id(811),
              household_destination_id: household ? undefined : joint.id,
              account_id: joint.id,
              account: joint.name,
              name: household ? 'Rent' : joint.name,
              user_id: alex.user_id,
              direction: household ? 'income' : 'cost',
              amount: '800.00',
              monthly: '800.00',
              full_amount: '800.00',
              category_id: undefined,
              category: '',
              currency: 'EUR',
              saving: false,
              estimate: false,
              interval: 'monthly',
              next_due_on: '2027-01-01',
              counterparty_name: '',
              counterparty_iban: '',
            },
          ]
        : []
    if (demo && dues.length) {
      const base = dues[0]!
      const second = state.accounts.find((a) => a.id === id(104))!
      if (!household) dues.pop()
      dues.push({
        ...base,
        id: id(814),
        account_id: second.id,
        account: second.name,
        household_destination_id: household ? undefined : second.id,
        name: household ? 'Food' : second.name,
        amount: '200.00',
        monthly: '200.00',
        full_amount: '200.00',
      })
      if (household)
        dues.push({
          ...base,
          id: id(815),
          name: 'Rent',
          user_id: sam.user_id,
          amount: '600.00',
          monthly: '600.00',
          full_amount: '600.00',
        })
    }
    const entries = [
      ...dues,
      ...costs,
      ...receipts
        .filter(
          (r) =>
            (!household && counting !== 'contributions') ||
            state.accounts.some(
              (a) => a.id === r.account_id && (a.space.id === householdSpace.id) === household,
            ),
        )
        .map((r) => ({
          ...r,
          amount: household ? r.full_amount : r.amount,
          monthly: household ? r.full_amount : r.monthly,
          direction: 'income',
        })),
    ].filter(
      (row) =>
        (!q.get('account_id') || row.account_id === q.get('account_id')) &&
        (!q.get('category') || (row.category_id ?? 'unsorted') === q.get('category')),
    )
    const rows = entries
      .filter(
        (row) =>
          household ||
          q.get('layout') !== 'page' ||
          ('household_destination_id' in row && row.household_destination_id) ||
          !state.accounts.some((a) => a.id === row.account_id && a.space.id === householdSpace.id),
      )
      .filter((row) => !q.get('direction') || row.direction === q.get('direction'))
      .sort((a, b) => a.direction.localeCompare(b.direction) || a.next_due_on.localeCompare(b.next_due_on))
    if (resource === 'exports') {
      response.writeHead(200, { 'Content-Type': 'text/csv' })
      return response.end(
        ['direction,name', ...rows.map((row) => [row.direction, row.name].join(','))].join('\n'),
      )
    }
    const sum = (direction: string) =>
      entries
        .filter((r) => !r.estimate && r.direction === direction)
        .reduce(
          (n, r) =>
            n +
            BigInt(r.monthly.split('.')[0]!) * 100n +
            BigInt((r.monthly.split('.')[1] ?? '').padEnd(2, '0').slice(0, 2)),
          0n,
        )
    const decimal = (n: bigint): string =>
      n < 0n ? '-' + decimal(-n) : String(n / 100n) + '.' + String(n % 100n).padStart(2, '0')
    const income = sum('income'),
      fixed = sum('cost')
    const first = receipts[0]
    return send(response, 200, {
      rows,
      paid_up_contract_ids: paidUp.map((c) => c.id),
      confirmed: entries.length
        ? [
            {
              income: decimal(income),
              fixed: decimal(fixed),
              savings: '0.00',
              remaining: decimal(income - fixed),
              currency: 'EUR',
            },
          ]
        : [],
      groups: first
        ? [
            {
              currency: first.currency,
              direction: 'income',
              interval: first.interval,
              amount: first.amount,
              monthly: first.monthly,
              items: rows.filter((row) => row.direction === 'income'),
            },
          ]
        : [],
      totals: first
        ? [
            {
              currency: first.currency,
              income: first.amount,
              fixed: '0',
              savings: '0',
              remaining: first.amount,
            },
          ]
        : [],
      dismissed: dismissedIncome.filter((r) =>
        state.accounts.some((a) => a.id === r.account_id && (a.space.id === householdSpace.id) === household),
      ),
    })
  }
  if (resource === 'overview') {
    const period = periodOf(url.searchParams.get('month'))
    const month = period.month
    const view = url.searchParams.get('view') === 'household' ? 'household' : 'person'
    const accountId = url.searchParams.get('account_id')
    const figures = statisticsOf(view, month).currencies[0]
    const visible = (id: string) =>
      (!accountId || id === accountId) &&
      state.accounts.some((a) => a.id === id && (view === 'person' || a.space.id === householdSpace.id))
    const rows = state.transactions.filter(
      (row) => visible(row.account_id) && row.booking_date >= period.from && row.booking_date <= period.to,
    )
    const next = [
      ...state.contracts
        .filter((c) => !c.ended)
        .map((c) => ({ ...c, kind: 'payment', amount: '-' + (view === 'person' ? c.my_amount : c.amount) })),
      ...receipts.map((r) => ({
        ...r,
        amount: view === 'household' ? r.full_amount : r.amount,
        kind: 'income',
      })),
    ]
      .filter(
        (r) =>
          visible(r.account_id) &&
          r.next_due_on >= today() &&
          !state.transactions.some(
            (t) => t.recurring_link?.target_id === r.id && t.recurring_link.due_on === r.next_due_on,
          ),
      )
      .sort((a, b) => a.next_due_on.localeCompare(b.next_due_on))
      .slice(0, 4)
      .map((r) => ({ ...r, target_id: r.id, due: r.next_due_on }))
    const example = !accountId && view === 'person' && month === period.running_month
    const income = example
      ? '2965.00'
      : rows
          .filter((r) => !r.amount.startsWith('-'))
          .reduce((n, r) => amountChange(n, '-' + r.amount), '0.00')
    const spending = example
      ? '1948.40'
      : rows.filter((r) => r.amount.startsWith('-')).reduce((n, r) => amountChange(n, r.amount), '0.00')
    const saved = example ? '300.00' : '0.00'
    const account = state.accounts[0]
    const open = month === period.running_month && (settings.include_open ?? true)
    const lines = example && open && account ? openPayments(account.id, period.to) : []
    const due = (kinds: string[]) => lines.filter((line) => kinds.includes(line.kind))
    const add = (rows: { amount: string }[], start = '0.00') =>
      rows.reduce((sum, row) => amountChange(sum, row.amount), start)
    const incomeOpen = add(due(['income'])).replace('-', '')
    const costsOpen = add(due(['payment']))
    const savingOpen = add(due(['saving']))
    const savingTotal = amountChange(saved, '-' + savingOpen)
    const left = [spending, costsOpen, savingTotal].reduce(
      amountChange,
      amountChange(income, '-' + incomeOpen),
    )
    return send(response, 200, {
      period,
      open: lines,
      period_choices: {
        from: monthDays(today().slice(0, 7)).from,
        to: monthDays(today().slice(0, 7)).to,
        salaries: salaries(),
      },
      settings,
      monthly:
        account && (example || rows.length)
          ? [
              {
                currency: 'EUR',
                income,
                spending,
                saved,
                remainder: amountChange(amountChange(income, spending), saved),
                ...(open
                  ? {
                      income_open: incomeOpen,
                      income_open_count: due(['income']).length,
                      costs_open: costsOpen,
                      costs_open_count: due(['payment']).length,
                      saving_open: savingOpen,
                    }
                  : {}),
                saving_total: savingTotal,
                left,
                ...(period.days_left && !left.startsWith('-')
                  ? { per_day: (Math.floor((Number(left) * 100) / period.days_left) / 100).toFixed(2) }
                  : {}),
                categories: example ? (figures?.categories ?? []) : [],
              },
            ]
          : [],
      recent: rows.slice(0, 4).map((transaction) => ({
        transaction,
        counted_amount: transaction.amount,
        counted_eur: 'amount_eur' in transaction ? transaction.amount_eur : undefined,
      })),
      next,
      defaults: state.accounts.map((a) => ({ account_id: a.id, included: true })),
      fallback: false,
      upcoming: [],
      cutoff: settings.horizon === 'salary' ? '2026-06-24' : '2026-06-30',
      currencies: account
        ? [
            {
              currency: 'EUR',
              remaining: '850.00',
              lines: [
                { account_id: account.id, name: account.name, kind: 'balance', amount: '1000.00' },
                {
                  account_id: account.id,
                  name: 'Salary',
                  kind: 'estimate',
                  amount: '300.00',
                  due: '2026-06-25',
                },
                {
                  account_id: account.id,
                  name: 'Rent',
                  kind: 'payment',
                  amount: '-450.00',
                  due: '2026-06-28',
                },
              ],
            },
          ]
        : [],
    })
  }

  if (resource === 'accounts') {
    if (!item) {
      if (method === 'POST') {
        const account = {
          ...seed(Date.now()).accounts[0]!,
          id: id(counter++),
          name: String(body.name),
          kind: body.kind as 'cash',
          currency: String(body.currency),
          iban: null,
          space: personalSpace,
          shares: [],
          my_share_percent: '100',
          balance: { amount: String(body.balance), as_of: String(body.date) },
          my_balance: String(body.balance),
          balances: [
            {
              currency: String(body.currency),
              balance: { amount: String(body.balance), as_of: String(body.date) },
              my_balance: String(body.balance),
            },
          ],
          connected: false,
          connection_state: null,
          synced_at: null,
        }
        state.accounts.push(account)
        return send(response, 201, account)
      }
      if (failing) return problem(response, 500, 'internal')
      if (url.searchParams.get('connections') === 'true') {
        return send(
          response,
          200,
          page(
            state.accounts
              .filter((a) => a.connected || a.connection_id)
              .map((a) => ({
                ...a,
                connection_id: a.connection_id ?? state.connections[0]?.id,
                enabled: a.enabled ?? true,
              })),
          ),
        )
      }
      return send(
        response,
        200,
        page(
          state.accounts
            .filter((a) => a.enabled !== false)
            .map((a) => ({
              ...a,
              balances: a.balances.map((b) =>
                b.currency === 'EUR' && b.balance
                  ? { ...b, balance: { ...b.balance, amount_eur: b.balance.amount } }
                  : b,
              ),
            })),
        ),
      )
    }
    const account = state.accounts.find((entry) => entry.id === item)
    if (!account) return problem(response, 404, 'not_found')
    if (action === 'enabled') {
      account.enabled = Boolean(body.enabled)
      return send(response, 204)
    }
    if (action === 'positions') {
      return send(response, 200, { ...page(positions), valuation: account.valuation })
    }
    if (action === 'balance') {
      const [before] = account.balances
      account.balance = { amount: String(body.amount), as_of: String(body.date), source: 'manual' }
      account.my_balance = String(body.amount)
      account.balances = [
        { ...before, currency: account.currency, balance: account.balance, my_balance: account.my_balance },
      ]
      return send(response, 200, account)
    }
    if (action === 'picture') {
      if (method === 'PUT' && account.connected) return problem(response, 409, 'account_connected')
      if (method === 'DELETE') {
        account.picture_id = null
        return send(response, 204)
      }
      if (String(body.file).includes('%PDF')) return problem(response, 422, 'file_type_unsupported')
      account.picture_id = id(counter++)
      return send(response, 200, account)
    }
    if (action === 'interest' || action === 'interest-terms') {
      const interestAnswer = (): Schemas['AccountInterest'] => {
        const terms = [...(state.interestTerms[account.id] ?? [])].sort((a, b) =>
          b.valid_from.localeCompare(a.valid_from),
        )
        const nowDay = today()
        const active =
          account.kind === 'fixed_term'
            ? (terms.find((t) => t.valid_from <= nowDay && t.ends_on !== null && nowDay < t.ends_on) ?? null)
            : (terms.find((t) => t.valid_from <= nowDay) ?? null)
        const current: Schemas['InterestCurrent'] | null = active
          ? {
              term_id: active.id,
              rate: active.rate,
              payout: active.payout,
              valid_from: active.valid_from,
              ends_on: active.ends_on,
              amount_limit: active.amount_limit,
              base_rate: active.base_rate,
            }
          : null
        const year: Schemas['InterestYear'] | null =
          current && account.balance
            ? { from: `${nowDay.slice(0, 4)}-01-01`, earned: '82.19', expected: '164.00' }
            : null
        const rawSuggestion = state.interestSuggestions[account.id] ?? null
        const suggestion =
          rawSuggestion && (!current || !sameAmount(current.rate, rawSuggestion.rate)) ? rawSuggestion : null
        return { terms, current, year, suggestion, payouts: [] }
      }
      if (action === 'interest') {
        if (failing) return problem(response, 500, 'internal')
        return send(response, 200, interestAnswer())
      }
      if (account.managed_by.user_id !== alex.user_id) return problem(response, 403, 'not_manager')
      const terms = (state.interestTerms[account.id] ??= [])
      if (method === 'DELETE') {
        const idx = terms.findIndex((t) => t.id === sub)
        if (idx < 0) return problem(response, 404, 'not_found')
        terms.splice(idx, 1)
        return send(response, 204)
      }
      const input = body as unknown as Schemas['InterestTermInput']
      const conflict = terms.some(
        (t) =>
          t.id !== sub &&
          (account.kind === 'savings'
            ? t.valid_from === input.valid_from
            : t.ends_on !== null &&
              typeof input.ends_on === 'string' &&
              input.valid_from < t.ends_on &&
              t.valid_from < input.ends_on),
      )
      if (conflict) return problem(response, 409, 'interest_term_overlaps')
      const entry: Schemas['InterestTerm'] = {
        id: sub || id(counter++),
        valid_from: input.valid_from,
        rate: input.rate,
        payout: input.payout,
        ends_on: input.ends_on ?? null,
        amount_limit: input.amount_limit ?? null,
        base_rate: input.base_rate ?? null,
      }
      if (method === 'PUT') {
        const idx = terms.findIndex((t) => t.id === sub)
        if (idx < 0) return problem(response, 404, 'not_found')
        terms[idx] = entry
        return send(response, 200, interestAnswer())
      }
      terms.push(entry)
      return send(response, 201, interestAnswer())
    }
    if (action === 'import-preview') return send(response, 200, previewOf(body))
    if (action === 'imports') {
      if (method === 'GET') {
        return send(response, 200, page(state.imports.filter((entry) => entry.account_id === account.id)))
      }
      if (method === 'DELETE') {
        state.imports = state.imports.filter((entry) => entry.id !== sub)
        return send(response, 204)
      }
      const inserted = 2 + (JSON.parse(String(body.include ?? '[]')) as number[]).length
      const entry = {
        id: id(counter++),
        account_id: account.id,
        created_at: new Date().toISOString(),
        format: 'csv' as const,
        inserted,
        first_date: today(),
        last_date: today(),
      }
      state.imports.unshift(entry)
      return send(response, 201, { import_id: entry.id, inserted })
    }
    if (action === 'assignment') {
      const shares = (body.shares ?? []) as { user_id: string; percent: string }[]
      if (body.household_id === null) Object.assign(account, { space: personalSpace, shares: [] })
      else {
        account.space = householdSpace
        const members = state.household?.members ?? []
        account.shares = members.map((member) => ({
          user_id: member.user_id,
          name: member.name,
          email: member.email,
          percent: body.shares
            ? (shares.find((share) => share.user_id === member.user_id)?.percent ?? '0')
            : '50',
        }))
        const total = account.shares.reduce((sum, share) => sum + Math.round(Number(share.percent) * 100), 0)
        if (total > 10_000) return problem(response, 422, 'shares_exceed')
        account.unassigned_percent = String((10_000 - total) / 100)
        account.my_share_percent =
          account.shares.find((share) => share.user_id === alex.user_id)?.percent ?? '0'
      }
      return send(response, 200, account)
    }
    if (method === 'PATCH') {
      if (body.name) account.name = String(body.name)
      if (body.kind) {
        account.kind = body.kind as typeof account.kind
        account.kind_confirmation_needed = false
      }
      if (body.institution || body.clear_institution) {
        account.institution = (body.institution as Schemas['Institution'] | undefined) ?? null
        account.logo_id = logoOf(account.institution?.name).logo_id ?? null
      }
      if (account.bank_name && (body.reset_name || body.name)) {
        account.name_overridden = !body.reset_name
        if (body.reset_name) account.name = account.bank_name
      }
      if (account.bank_kind && (body.reset_kind || body.kind)) {
        account.kind_overridden = !body.reset_kind
        if (body.reset_kind) account.kind = account.bank_kind
      }
    }
    if (method === 'DELETE') {
      if (account.connected) return problem(response, 409, 'account_connected')
      if (account.valuation?.linked) return problem(response, 409, 'account_depot_linked')
      state.accounts = state.accounts.filter((entry) => entry !== account)
      return send(response, 204)
    }
    return send(response, 200, account)
  }

  if (resource === 'net-worth') {
    const view = url.searchParams.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    return send(response, 200, {
      ...netWorthOf(
        view,
        url.searchParams.get('month') ?? periodOf(null).month,
        state.accounts,
        url.searchParams.get('all') === 'true',
      ),
      ...(url.searchParams.has('period') ? { period: periodOf(url.searchParams.get('month')) } : {}),
    })
  }

  if (resource === 'recipient-groups') {
    if (method === 'GET') return send(response, 200, { items: personalGroups })
    const input = body as Schemas['RecipientGroupInput']
    const group = {
      id: id(counter++),
      name: input.name,
      aliases: (input.add ?? []).map((seed) => ({
        id: id(counter++),
        kind: seed.kind,
        value: state.transactions.find((t) => t.id === seed.transaction_id)!.counterparty_name.toLowerCase(),
      })),
    }
    personalGroups.push(group)
    return send(response, 201, group)
  }
  if (resource === 'recipients') {
    const transaction = state.transactions.find((t) => t.id === item)
    if (!transaction) return problem(response, 404, 'not_found')
    const group = personalGroups[0]
    const month = url.searchParams.get('to')!
    const from = url.searchParams.get('from')!
    const { items, total: native } =
      from >= before(`${month}-01`).slice(0, 7) && url.searchParams.get('side') === 'spending'
        ? recipientPayments(transaction.counterparty_name, url.searchParams.get('view')!, {
            from: monthDays(from).from,
            to: monthDays(month).to,
          })
        : { items: [{ transaction, counted_amount: transaction.amount }], total: transaction.amount }
    const total =
      url.searchParams.get('reporting') === 'EUR' && 'amount_eur' in transaction
        ? transaction.amount_eur
        : native
    return send(response, 200, {
      name: group?.name ?? transaction.counterparty_name,
      group_id: group?.id,
      count: items.length,
      total,
      average_months: 0,
      months: [{ month, total, eligible: false }],
      payments: page(items),
    })
  }
  if (resource === 'statistics') {
    const query = url.searchParams
    const view = query.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    if (!item) {
      const period = periodOf(query.get('month'))
      const month = period.month
      const named = <T extends Schemas['Statistics']>(report: T) => ({
        ...report,
        period,
        currencies: report.currencies.map((entry) => ({
          ...entry,
          months: entry.months.map((row) => ({ ...row, ...daysOf(row.month) })),
          balances: entry.balances.map((row) => ({ ...row, ...daysOf(row.month) })),
        })),
      })
      if (reports) return send(response, 200, named(reportStatistics(state, view, month)))
      const figures = named(statisticsOf(view, month))
      const name = 'Green Grocer'
      const { items, total } = recipientPayments(name, view, daysOf(month))
      const currency = figures.currencies[0]!
      currency.counterparties = ['Green Grocer', 'City Utilities', 'Corner Bakery']
        .flatMap((name) => {
          const group = recipientPayments(name, view, daysOf(month))
          return group.items.length ? [{ name, spent: group.total.slice(1) }] : []
        })
        .sort((a, b) => b.spent.localeCompare(a.spent, 'en', { numeric: true }))
      const first = items[0]
      if (first)
        currency.recipients = [
          { name, transaction_id: first.transaction.id, count: items.length, side: 'spending', total },
        ]
      return send(response, 200, state.accounts.length ? figures : { ...figures, currencies: [] })
    }
    if (reports) return send(response, 200, page(reportList(state, view, query)))
    const name = query.get('counterparty')
    if (name && query.get('from') === query.get('to')) {
      const days = (query.has('period') ? daysOf : monthDays)(query.get('from')!)
      return send(response, 200, page(recipientPayments(name, view, days).items))
    }
    // A few of the stored transactions stand for those behind any figure: money out for spending.
    const spent = query.get('figure') === 'spending'
    const unsorted = query.get('unsorted') === 'true'
    const behind = state.transactions
      .filter((entry) => !spent || entry.amount.startsWith('-'))
      .filter((entry) => !unsorted || !entry.category_id)
      .slice(0, 5)
    const items = behind.map((transaction) => {
      const shared = transaction.space_id === householdSpace.id && view === 'person'
      const counted = shared ? (Number(transaction.amount) / 2).toFixed(2) : transaction.amount
      return { transaction, counted_amount: counted }
    })
    return send(response, 200, page(items))
  }

  if (resource === 'pending-transactions') {
    if (item) {
      const entry = state.pending.find((row) => row.id === item)
      return entry ? send(response, 200, entry) : problem(response, 404, 'not_found')
    }
    const query = url.searchParams
    const text = (query.get('q') ?? '').toLowerCase()
    const items = state.pending.filter(
      (entry) =>
        (!query.get('account_id') || entry.account_id === query.get('account_id')) &&
        (!query.get('space_id') || entry.space_id === query.get('space_id')) &&
        (!query.get('from') || entry.date >= query.get('from')!) &&
        (!query.get('to') || entry.date <= query.get('to')!) &&
        `${entry.counterparty_name} ${entry.purpose}`.toLowerCase().includes(text),
    )
    return send(response, 200, page(items))
  }

  if (resource === 'contract-summary') {
    return send(response, 200, summaryOf(url.searchParams.get('scope')!))
  }

  if (resource === 'contract-document-counts') {
    const contract = url.searchParams.get('contract_id')
    const account = url.searchParams.get('account_id')
    const going = state.documents.filter((document) => {
      const held = state.contracts.find((entry) => entry.id === document.contract_id)
      return held && (!contract || held.id === contract) && (!account || held.account_id === account)
    })
    return send(response, 200, { documents: going.length })
  }

  if (resource === 'contract-documents') {
    if (method === 'DELETE') {
      state.documents = state.documents.filter((entry) => entry.id !== item)
      return send(response, 204)
    }
    response.writeHead(200, { 'Content-Type': 'application/pdf' })
    return response.end('%PDF-1.7')
  }

  if (resource === 'contracts' && action === 'documents') {
    if (method === 'GET') {
      return send(response, 200, page(state.documents.filter((entry) => entry.contract_id === item)))
    }
    const document = {
      id: id(counter++),
      contract_id: item!,
      name: 'letter.pdf',
      content_type: 'application/pdf' as const,
      size_bytes: 2048,
      created_at: new Date().toISOString(),
    }
    state.documents.push(document)
    return send(response, 201, document)
  }

  if (resource === 'contracts') {
    if (method === 'GET') return send(response, 200, page(state.contracts))
    if (!item) {
      const created = contractOf(body, id(counter++))
      state.contracts.push(created)
      // A contract takes the suggestion of the same recipient with it.
      state.suggestions = state.suggestions.filter(
        (entry) => entry.counterparty_name !== created.counterparty_name,
      )
      return send(response, 201, created)
    }
    const index = state.contracts.findIndex((entry) => entry.id === item)
    if (index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.contracts.splice(index, 1)
      return send(response, 204)
    }
    state.contracts[index] = contractOf(body, item)
    return send(response, 200, state.contracts[index])
  }

  if (resource === 'contract-suggestions') {
    if (!item) return send(response, 200, page(state.suggestions))
    const suggestion = state.suggestions.find((entry) => entry.id === item)
    if (!suggestion) return problem(response, 404, 'not_found')
    const { space_id, account_id, counterparty_name, counterparty_iban } = suggestion
    const { amount, currency, interval, last_charge_on } = suggestion
    state.suggestions = state.suggestions.filter((entry) => entry !== suggestion)
    state.rejections.push({
      id: id(counter++),
      space_id,
      account_id,
      counterparty_name,
      counterparty_iban,
      amount,
      currency,
      interval,
      last_charge_on,
      suggestion,
    })
    return send(response, 204)
  }

  if (resource === 'contract-rejections') {
    if (!item) return send(response, 200, page(state.rejections))
    const rejection = state.rejections.find((entry) => entry.id === item)
    if (!rejection) return problem(response, 404, 'not_found')
    state.rejections = state.rejections.filter((entry) => entry !== rejection)
    state.suggestions.push(rejection.suggestion)
    return send(response, 204)
  }

  if (resource === 'category-review') return send(response, 200, { category_ids: [] })
  if (resource === 'categories') {
    if (!item) {
      if (method === 'GET')
        return send(
          response,
          200,
          page(
            state.categories.map((entry) => {
              const main = state.categories.find((c) => c.id === entry.parent_id) ?? entry
              return {
                ...entry,
                icon: main.icon ?? 'tag',
                color: main.color ?? 'slate',
                month_count: state.transactions.filter(
                  (row) =>
                    row.booking_date.startsWith(today().slice(0, 7)) &&
                    (row.category_id === entry.id ||
                      state.categories.some(
                        (child) => child.id === row.category_id && child.parent_id === entry.id,
                      )),
                ).length,
              }
            }),
          ),
        )
      const parent = state.categories.find((entry) => entry.id === body.parent_id)
      const category = {
        id: id(counter++),
        space_id: String(body.space_id),
        parent_id: parent?.id ?? null,
        key: null,
        name: String(body.name),
        kind: parent?.kind ?? (body.kind as 'spending'),
        color: body.color as Schemas['CategoryColor'],
        icon: body.icon as Schemas['CategoryIcon'],
      }
      state.categories.push(category)
      return send(response, 201, category)
    }
    const category = state.categories.find((entry) => entry.id === item)
    if (!category) return problem(response, 404, 'not_found')
    if (method === 'PATCH') {
      category.name = body.name === null ? null : String(body.name)
      if (body.color) category.color = body.color as Schemas['CategoryColor']
      if (body.icon) category.icon = body.icon as Schemas['CategoryIcon']
      return send(response, 200, category)
    }
    const gone = state.categories
      .filter((entry) => entry.id === item || entry.parent_id === item)
      .map((entry) => entry.id)
    const users = [...state.transactions, ...state.rules].filter(
      (entry) => entry.category_id && gone.includes(entry.category_id),
    )
    const replacement = url.searchParams.get('replacement_id')
    if (users.length > 0 && !replacement) return problem(response, 409, 'category_in_use')
    for (const entry of users) entry.category_id = replacement!
    state.categories = state.categories.filter((entry) => !gone.includes(entry.id))
    return send(response, 204)
  }

  if (resource === 'forecast') {
    const view = url.searchParams.get('view') as 'person' | 'household'
    if (view === 'household' && !state.household) return problem(response, 404, 'not_found')
    if (failing) return problem(response, 500, 'internal')
    const forecast = forecastOf(view, today(), state.accounts, state.goals, state.forecastInterest)
    if (reports)
      for (const currency of forecast.currencies)
        for (const payment of currency.schedule ?? []) {
          payment.name =
            (
              {
                'Annual insurance': 'Haftpflicht',
                'Annual bonus': 'Jahresbonus',
                Rent: 'Miete',
                'Savings plan': 'Sparplan',
                'Monthly salary': 'Gehalt',
              } as Record<string, string>
            )[payment.name] ?? payment.name
        }
    if (state.interestTax[view === 'person' ? personalSpace.id : householdSpace.id]?.enabled) {
      for (const c of forecast.currencies) {
        if (c.currency === 'EUR') {
          c.after_tax = true
          c.estimated_tax = '52.00'
          for (const m of c.months) {
            m.after_tax = true
            m.estimated_tax = '4.00'
          }
        }
      }
    }
    if (short) {
      for (const entry of forecast.currencies) {
        Object.assign(entry, {
          suggest_income: receipts.some(
            (r) =>
              r.estimate &&
              r.currency === entry.currency &&
              (view === 'household'
                ? r.account_id === id(103)
                : counting === 'share' || r.account_id !== id(103)),
          ),
          schedule: [],
          receipts_per_month: undefined,
          full_months: 1,
          usual: null,
          months: [],
          left_per_month: null,
        })
        Object.assign(entry, { goals_per_month: null, goals_state: null })
      }
    }
    return send(response, 200, forecast)
  }

  if (resource === 'projects') {
    if (!item) {
      if (method === 'GET') return send(response, 200, page(state.projects.map(projectOf)))
      const created = { ...emptyProject, ...(body as Partial<Schemas['Project']>), id: id(counter++) }
      state.projects.push(created as Schemas['Project'])
      return send(response, 201, projectOf(created as Schemas['Project']))
    }
    const found = state.projects.find((entry) => entry.id === item)
    if (!found) return problem(response, 404, 'not_found')
    const held = state.transactions.filter((entry) => entry.project_ids.includes(found.id))
    if (action === 'close' || action === 'reopen') {
      found.closed_at = action === 'close' ? new Date().toISOString() : null
      return send(response, 200, projectOf(found))
    }
    if (action === 'transactions' && method === 'GET') {
      const items = held.map((transaction) => ({ transaction, counted_amount: transaction.amount }))
      return send(response, 200, { items, next_cursor: null })
    }
    if (method === 'GET') {
      const project = projectOf(found)
      const currencies = project.spent.map(({ currency, amount }) => ({
        currency,
        spent: amount,
        categories: [{ category_ids: [], spent: amount, subcategories: [] }],
      }))
      return send(response, 200, { project, currencies })
    }
    if (method === 'DELETE' && !action) {
      state.projects = state.projects.filter((entry) => entry !== found)
      for (const entry of held) entry.project_ids = entry.project_ids.filter((other) => other !== found.id)
      return send(response, 204)
    }
    if (found.closed_at) return problem(response, 409, 'project_closed')
    if (action === 'transactions') {
      const entry = state.transactions.find((transaction) => transaction.id === sub)
      if (!entry) return problem(response, 404, 'not_found')
      move(entry, found, method === 'PUT')
      return method === 'PUT' ? send(response, 200, entry) : send(response, 204)
    }
    if (action === 'add-transactions' || action === 'remove-transactions') {
      const add = action === 'add-transactions'
      const skipped = new Map<Schemas['ProjectSkipReason'], number>()
      let changed = 0
      for (const wanted of body.transaction_ids as string[]) {
        const entry = state.transactions.find((transaction) => transaction.id === wanted)!
        const inside = entry.project_ids.includes(found.id)
        const reason =
          add && found.space_id === householdSpace.id && entry.space_id !== householdSpace.id
            ? 'not_household'
            : add === inside
              ? add
                ? 'already_in_project'
                : 'not_in_project'
              : null
        if (reason) skipped.set(reason, (skipped.get(reason) ?? 0) + 1)
        else {
          move(entry, found, add)
          changed++
        }
      }
      return send(response, 200, {
        changed,
        moved: 0,
        skipped: [...skipped].map(([reason, count]) => ({ reason, count })),
      })
    }
    Object.assign(found, body)
    return send(response, 200, projectOf(found))
  }

  if (resource === 'goals') {
    if (method === 'GET') {
      if (failing) return problem(response, 500, 'internal')
      return send(response, 200, page(state.goals))
    }
    const index = state.goals.findIndex((entry) => entry.id === item)
    if (item && index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.goals.splice(index, 1)
      return send(response, 204)
    }
    const input = body as unknown as Schemas['GoalInput']
    const taken = state.goals.some(
      (entry) => entry.id !== item && input.account_id !== null && entry.account_id === input.account_id,
    )
    if (taken) return problem(response, 409, 'goal_account_used')
    const account = state.accounts.find((entry) => entry.id === input.account_id)
    const saved =
      input.saved ?? account?.balances.find((entry) => entry.currency === input.currency)?.my_balance ?? null
    const before = state.goals[index]
    const changed: Schemas['Goal'] = {
      ...input,
      id: before?.id ?? id(counter++),
      space_id: before?.space_id ?? input.space_id,
      currency: before?.currency ?? input.currency,
      saved,
      missing: saved === null ? null : Math.max(Number(input.amount) - Number(saved), 0).toFixed(2),
      per_month: null,
      after_tax: false,
      estimated_tax: '0.00',
      interest: null,
      state: 'open',
    }
    if (before) state.goals[index] = changed
    else state.goals.push(changed)
    return send(response, before ? 200 : 201, changed)
  }

  if (resource === 'budgets') {
    if (method === 'GET') {
      if (failing) return problem(response, 500, 'internal')
      return send(response, 200, {
        ...page(state.budgets),
        period: periodOf(null),
        monthly: [personalSpace, householdSpace].flatMap((space) => {
          const entries = state.budgets.filter((b) => b.space_id === space.id && b.period === 'monthly')
          const sum = (field: 'amount' | 'available' | 'spent' | 'left') =>
            entries
              .reduce((total, b) => {
                const [whole, fraction = ''] = b[field].split('.')
                return total + BigInt(whole + fraction.padEnd(4, '0'))
              }, 0n)
              .toString()
              .padStart(5, '0')
              .replace(/(....)$/, '.$1')
          return entries.length
            ? [
                {
                  space_id: space.id,
                  currency: 'EUR',
                  count: entries.length,
                  over: entries.filter((b) => b.state === 'over').length,
                  limits: sum('amount'),
                  available: sum('available'),
                  spent: sum('spent'),
                  remaining: sum('left'),
                },
              ]
            : []
        }),
      })
    }
    if (!item) {
      const category = state.categories.find((entry) => entry.id === body.category_id)
      if (!category) return problem(response, 404, 'not_found')
      const input = body as unknown as Schemas['BudgetInput']
      const taken = state.budgets.some(
        (entry) =>
          entry.category_id === category.id &&
          entry.period === input.period &&
          entry.currency === input.currency,
      )
      if (taken) return problem(response, 409, 'budget_exists')
      const month = today().slice(0, 7)
      const created: Schemas['Budget'] = {
        ...input,
        id: id(counter++),
        space_id: category.space_id,
        category_ids: [category.id],
        carried: '0.00',
        available: input.amount,
        spent: '0.00',
        left: input.amount,
        expected: null,
        state: 'ok',
        from: month,
        to: month,
      }
      state.budgets.push(created)
      return send(response, 201, created)
    }
    const budget = state.budgets.find((entry) => entry.id === item)
    if (!budget) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.budgets = state.budgets.filter((entry) => entry !== budget)
      return send(response, 204)
    }
    Object.assign(budget, body, { available: String(body.amount) })
    return send(response, 200, budget)
  }

  if (resource === 'category-rules') {
    if (item === 'preview') {
      const target = state.categories.find((entry) => entry.id === body.category_id)
      if (!target) return problem(response, 404, 'not_found')
      const draft = {
        ...(body as unknown as Schemas['CategoryRuleInput']),
        // A new rule is the newest one.
        id: String(body.rule_id ?? id(counter)),
        space_id: target.space_id,
      }
      const rules = [...state.rules.filter((entry) => entry.id !== draft.id), draft]
      const items = state.transactions
        .filter((entry) => matches(draft, entry))
        .map((transaction) => {
          const next = sorted(rules, transaction)
          return {
            transaction,
            new_category_id: next.category_id,
            changed:
              next.category_id !== transaction.category_id ||
              next.category_source !== transaction.category_source,
          }
        })
      const start = Number(body.cursor ?? 0)
      const end = start + Number(body.limit ?? 50)
      return send(response, 200, {
        matched: items.length,
        changed: items.filter((entry) => entry.changed).length,
        items: items.slice(start, end),
        next_cursor: end < items.length ? String(end) : null,
        version: 'a'.repeat(64),
      })
    }
    if (method === 'GET') return send(response, 200, page(state.rules))
    if (method === 'DELETE') {
      state.rules = state.rules.filter((entry) => entry.id !== item)
      return send(response, 204)
    }
    const category = state.categories.find((entry) => entry.id === body.category_id)
    if (!category) return problem(response, 404, 'not_found')
    const rule = {
      ...(body as unknown as Schemas['CategoryRuleInput']),
      id: item ?? id(counter++),
      space_id: category.space_id,
      category_id: category.id,
    } as Schemas['CategoryRule']
    state.rules = item
      ? state.rules.map((entry) => (entry.id === item ? rule : entry))
      : [...state.rules, rule]
    if (resort)
      state.transactions = state.transactions.map((entry) => ({ ...entry, ...sorted(state.rules, entry) }))
    return send(response, item ? 200 : 201, rule)
  }

  if (resource === 'conversations') {
    const ask = () => {
      const question = answeredQuestion(counter++, String(body.question))
      if (answers !== 'sentence') question.answer = null
      if (answers === 'limited')
        Object.assign(question.queries[0]!, {
          tool: 'contracts',
          from: '',
          to: '',
          category_ids: [],
          categories: [],
          space_id: personalSpace.id,
        })
      if (answers === 'failed')
        Object.assign(question, { state: 'failed', error_code: 'budget_spent', queries: [] })
      return question
    }
    if (!item) {
      if (method === 'GET') return send(response, 200, { items: state.conversations, next_cursor: null })
      const question = ask()
      const now = question.created_at
      const conversation = {
        id: id(counter++),
        title: question.question,
        has_household_data: false,
        created_at: now,
        updated_at: now,
        questions: [question],
      }
      state.conversations.unshift(conversation)
      return send(response, 201, conversation)
    }
    const conversation = state.conversations.find((entry) => entry.id === item)
    if (!conversation) return problem(response, 404, 'not_found')
    if (action === 'questions') {
      const question = ask()
      conversation.questions.push(question)
      return send(response, 201, question)
    }
    if (method === 'DELETE') {
      state.conversations = state.conversations.filter((entry) => entry !== conversation)
      return send(response, 204)
    }
    return send(response, 200, conversation)
  }
  if (resource === 'ai') return send(response, 200, state.ai)
  if (resource === 'spaces' && action === 'sorting')
    return method === 'POST'
      ? send(response, 204)
      : send(response, 200, {
          since: '1970-01-01T00:00:00Z',
          through: '2026-01-01T00:00:00Z',
          unsorted: 0,
          suggested: 0,
          recent: 0,
          proposals: 0,
          groups: [],
          items: [],
        })
  if (resource === 'spaces' && action === 'ai') {
    const space = state.ai.spaces.find((entry) => entry.space_id === item)
    if (!space) return problem(response, 404, 'not_found')
    if (sub === 'model' && path.endsWith('/test')) return send(response, 200, { result: 'success' })
    if (sub === 'model' && method === 'DELETE') {
      return send(response, 200, Object.assign(space, { revision: id(900), has_key: false, source: 'none' }))
    }
    if (sub === 'confirmation') {
      if (
        item === householdSpace.id &&
        otherApproval &&
        body.revision === otherApproval &&
        body.acknowledge_automation
      )
        Object.assign(space, { pending: false, automation_pending: false })
      return send(
        response,
        200,
        Object.assign(space, {
          confirmed: true,
          automation_confirmed: body.acknowledge_automation === true,
          enabled: !space.pending,
        }),
      )
    }
    if (body.enabled && !state.ai.available) return problem(response, 409, 'ai_unavailable')
    if (typeof body.auto_apply === 'boolean') space.auto_apply = body.auto_apply
    if (
      typeof body.auto_apply_threshold === 'number' &&
      body.auto_apply_threshold !== space.auto_apply_threshold
    ) {
      space.auto_apply_threshold = body.auto_apply_threshold
      if (item === householdSpace.id)
        Object.assign(space, {
          revision: id(counter++),
          confirmed: false,
          pending: true,
          automation_confirmed: false,
          automation_pending: true,
        })
    }
    space.enabled = Boolean(body.enabled) && !space.pending
    return send(response, 200, space)
  }
  if (resource === 'transactions' && action === 'category-suggestion') {
    const entry = state.transactions.find((transaction) => transaction.id === item)
    if (!entry?.suggestion) return problem(response, 404, 'not_found')
    entry.suggestion = null
    return send(response, 204)
  }

  if (resource === 'transactions' && action === 'category') {
    const entry = state.transactions.find((transaction) => transaction.id === item)
    if (!entry) return problem(response, 404, 'not_found')
    const value = method === 'PUT' ? (body.category_id as string | null) : null
    if (value === categoryId(householdSpace.id, 10)) entry.contribution_conflict = false
    entry.category_id = value
    entry.category_source = method === 'PUT' ? 'manual' : null
    entry.suggestion = null
    return send(response, 200, entry)
  }

  if (resource === 'recurring-payments') {
    return send(response, 200, page(state.transactions.filter((t) => t.recurring_link?.target_id === item)))
  }
  if (resource === 'transactions' && action === 'recurrence') {
    const booking = state.transactions.find((t) => t.id === item)!
    const income = !booking.amount.startsWith('-')
    const choices = income ? receipts : state.contracts.filter((t) => t.space_id === booking.space_id)
    if (method === 'GET')
      return send(response, 200, {
        income,
        interval: 'monthly',
        items: choices.map((t) => ({ ...t, matches: false, due_on: t.next_due_on })),
      })
    const choice = body as Schemas['PaymentChoice']
    const target = choices.find((t) => t.id === choice.target_id)
    booking.recurring_link = target
      ? {
          income,
          target_id: target.id,
          name: target.name,
          explicit: true,
          active: true,
          due_on: choice.due_on ?? booking.booking_date,
        }
      : { income, explicit: true, active: false, reason: 'removed' }
    return send(response, 204)
  }
  if (resource === 'transactions' && item) {
    const index = state.transactions.findIndex((entry) => entry.id === item)
    if (index < 0) return problem(response, 404, 'not_found')
    if (method === 'DELETE') {
      state.transactions.splice(index, 1)
      return send(response, 204)
    }
    Object.assign(state.transactions[index]!, body)
    return send(response, 200, state.transactions[index])
  }

  if (resource === 'transactions' && method === 'POST') {
    const account = state.accounts.find((entry) => entry.id === body.account_id)
    if (!account) return problem(response, 404, 'not_found')
    const entry = {
      id: id(counter++),
      account_id: account.id,
      account_name: account.name,
      space_id: account.space.id,
      booking_date: String(body.booking_date),
      value_date: null,
      amount: String(body.amount),
      currency: account.currency,
      counterparty_name: String(body.counterparty_name),
      counterparty_iban: '',
      purpose: String(body.purpose),
      bank_code: '',
      merchant_category_code: '',
      source: 'manual' as const,
      category_id: null,
      category_source: null,
      suggestion: null,
      tax_mark_id: null,
      project_ids: [],
    }
    state.transactions.unshift(entry)
    return send(response, 201, entry)
  }

  if (resource === 'exports' && item === 'tax-years') {
    response.writeHead(200, { 'Content-Type': 'application/zip' })
    return response.end('zip')
  }

  if (resource === 'file-storage') {
    return send(response, 200, { state: state.files ? 'ready' : 'not_configured' })
  }

  if (resource === 'tax-mark-counts') {
    const account = url.searchParams.get('account_id')
    const transaction = url.searchParams.get('transaction_id')
    const imported = url.searchParams.get('import_id')
    const taken = state.imports.find((entry) => entry.id === imported)
    const going = state.taxMarks.filter((mark) => {
      const booked = state.transactions.find((entry) => entry.id === mark.transaction_id)
      if (imported) return booked?.account_id === taken?.account_id && booked?.source === 'import'
      return (!account || booked?.account_id === account) && (!transaction || booked?.id === transaction)
    })
    const receipts = going.reduce((sum, mark) => sum + mark.receipts.length, 0)
    return send(response, 200, { marks: going.length, receipts })
  }

  if (resource === 'tax-kinds') return send(response, 200, page(state.taxKinds))

  if (resource === 'tax-years') {
    const years = [...new Set(state.taxMarks.map((mark) => mark.year))]
    const items = years.map((year) => {
      const marks = state.taxMarks.filter((mark) => mark.year === year)
      return { year, marks: marks.length, receipts: marks.flatMap((mark) => mark.receipts).length }
    })
    return send(response, 200, page(items))
  }

  if (resource === 'tax-receipts') {
    if (method === 'DELETE') {
      for (const mark of state.taxMarks) mark.receipts = mark.receipts.filter((entry) => entry.id !== item)
      return send(response, 204)
    }
    response.writeHead(200, { 'Content-Type': 'application/pdf' })
    return response.end('%PDF-1.7')
  }

  if (resource === 'tax-marks') {
    if (!item) {
      if (method === 'GET') {
        const year = Number(url.searchParams.get('year'))
        return send(response, 200, page(state.taxMarks.filter((mark) => mark.year === year)))
      }
      const booked = state.transactions.find((entry) => entry.id === body.transaction_id)
      if (!booked) return problem(response, 404, 'not_found')
      const chosen = body as unknown as Schemas['TaxMarkInput']
      const mark: Schemas['TaxMark'] = {
        id: id(counter++),
        transaction_id: booked.id,
        transaction_visible: true,
        booking_date: booked.booking_date,
        amount: booked.amount,
        currency: booked.currency,
        counterparty_name: booked.counterparty_name,
        account_name: booked.account_name,
        purpose: booked.purpose,
        kind_key: chosen.kind_key ?? null,
        kind_id: chosen.kind_id ?? null,
        kind_name: null,
        note: chosen.note ?? '',
        tax_year: chosen.tax_year ?? null,
        year: chosen.tax_year ?? Number(booked.booking_date.slice(0, 4)),
        receipts: [],
      }
      state.taxMarks.push(mark)
      booked.tax_mark_id = mark.id
      publish()
      return send(response, 201, mark)
    }
    const mark = state.taxMarks.find((entry) => entry.id === item)
    if (!mark) return problem(response, 404, 'not_found')
    if (action === 'receipts') {
      const receipt = {
        id: id(counter++),
        name: 'receipt.pdf',
        content_type: 'application/pdf' as const,
        size_bytes: 2048,
        created_at: new Date().toISOString(),
      }
      mark.receipts.push(receipt)
      return send(response, 201, receipt)
    }
    if (method === 'DELETE') {
      state.taxMarks = state.taxMarks.filter((entry) => entry !== mark)
      for (const entry of state.transactions) if (entry.tax_mark_id === mark.id) entry.tax_mark_id = null
      return send(response, 204)
    }
    if (method === 'PATCH') {
      const chosen = body as unknown as Schemas['TaxMarkUpdate']
      mark.kind_key = chosen.kind_key ?? null
      mark.note = chosen.note
      mark.tax_year = chosen.tax_year
      mark.year = chosen.tax_year ?? Number(mark.booking_date.slice(0, 4))
    }
    return send(response, 200, mark)
  }

  if (resource === 'exports') {
    if (item === 'data') return send(response, 200, { accounts: state.accounts })
    response.writeHead(200, { 'Content-Type': 'text/csv; charset=utf-8' })
    return response.end('name\r\n')
  }

  if (resource === 'transactions') {
    const query = url.searchParams
    const wanted = query.get('category_id')
    const categories = state.categories
      .filter((entry) => entry.id === wanted || entry.parent_id === wanted)
      .map((entry) => entry.id)
    const text = (query.get('q') ?? '').toLowerCase()
    const items = state.transactions.filter(
      (entry) =>
        (!query.get('account_id') || entry.account_id === query.get('account_id')) &&
        (!query.get('space_id') || entry.space_id === query.get('space_id')) &&
        (!query.get('from') || entry.booking_date >= query.get('from')!) &&
        (!query.get('to') || entry.booking_date <= query.get('to')!) &&
        (!wanted || categories.includes(entry.category_id ?? '')) &&
        (query.get('unsorted') !== 'true' || entry.category_id === null) &&
        `${entry.counterparty_name} ${entry.purpose}`.toLowerCase().includes(text),
    )
    const totals = new Map<string, string>()
    for (const row of items) {
      const eur = 'amount_eur' in row && typeof row.amount_eur === 'string' ? row.amount_eur : undefined
      const key = row.booking_date + (eur ? 'EUR' : row.currency)
      const amount = eur ?? row.amount
      const debit = amount.startsWith('-') ? amount.slice(1) : '-' + amount
      totals.set(key, amountChange(totals.get(key) ?? '0', debit))
    }
    const start = Number(query.get('cursor') ?? 0)
    const end = start + Number(query.get('limit') ?? 50)
    return send(response, 200, {
      excluded_bookings:
        query.get('reporting') === 'EUR'
          ? items.filter((row) => row.currency !== 'EUR' && !('amount_eur' in row)).length
          : undefined,
      items: items.slice(start, end).map((row) => ({
        ...row,
        day_total_eur: totals.get(row.booking_date + 'EUR'),
        filtered_count: items.length,
        day_totals: Object.fromEntries(
          [...totals]
            .filter(([key]) => key.startsWith(row.booking_date))
            .map(([key, value]) => [key.slice(10), value]),
        ),
        day_total: totals.get(row.booking_date + row.currency),
      })),
      next_cursor: end < items.length ? String(end) : null,
    })
  }

  if (resource === 'bank-applications') {
    if (method === 'GET') {
      return send(response, 200, {
        ...page(state.applications),
        redirect_url: 'https://api.example.com/v1/bank-callback',
      })
    }
    if (method === 'DELETE') {
      if (state.connections.length > 0) return problem(response, 409, 'application_in_use')
      state.applications = []
      return send(response, 204)
    }
    if (method === 'PATCH') {
      const access = state.applications.find((access) => access.id === item)
      if (!access) return problem(response, 404, 'not_found')
      access.name = String(body.name)
      return send(response, 204)
    }
    if (String(body.application_id).startsWith('wrong')) {
      return problem(response, 422, 'application_rejected')
    }
    const application = {
      id: id(counter++),
      provider: 'enablebanking',
      name: String(body.name ?? 'Enable Banking'),
      connection_count: 0,
      application_id: String(body.application_id),
      created_at: new Date().toISOString(),
    }
    state.applications.push(application)
    return send(response, 201, application)
  }

  if (resource === 'depot-connections') {
    if (!item) {
      if (method === 'GET') {
        return send(response, 200, {
          ...page(state.depots),
          redirect_url: 'https://api.example.com/v1/depot-callback',
        })
      }
      const connection: Schemas['DepotConnection'] = {
        id: id(counter++),
        provider: 'parqet',
        client_id: String(body.client_id),
        state: 'pending',
        error_code: null,
        reading: false,
        last_attempt_at: null,
        last_success_at: null,
        next_read_at: null,
        retry_at: null,
        links: [],
      }
      state.depots.push(connection)
      return send(response, 201, connection)
    }
    const connection = state.depots.find((entry) => entry.id === item)
    if (!connection) return problem(response, 404, 'not_found')
    if (action === 'authorize') {
      // Parqet is not part of the test: its page is the return to the app.
      connection.state = 'active'
      const portfolio = portfolios[connection.client_id]
      if (portfolio && !connection.links.length) {
        for (const [index, part] of portfolio.parts.entries()) {
          if (!part.amount) continue
          const target = connection.client_id === 'client-tr' ? [111, 115] : [112, 113, 114]
          const accountId = id(target[index] ?? 0)
          let account = state.accounts.find((a) => a.id === accountId)
          if (!account) {
            account = depotAccounts(Date.now()).find((a) => a.id === accountId)
            if (!account) continue
            state.accounts.push(account)
          }
          account.enabled = true
          account.connection_id = connection.id
          const at = new Date().toISOString()
          connection.links.push({
            account_id: account.id,
            account_name: account.name,
            kind: part.type === 'securities' ? 'securities' : 'clearing',
            portfolio_name: portfolio.name,
            portfolio_id: portfolio.id,
            part_id: part.id,
            currency: part.currency,
            started_at: at,
            failed: false,
          })
          connection.last_success_at = connection.last_attempt_at = at
          connection.next_read_at = new Date(Date.now() + 86_400_000).toISOString()
          const balance = { amount: part.amount, as_of: at.slice(0, 10) }
          account.balance = balance
          account.my_balance = part.amount
          account.balances = [{ currency: part.currency, balance, my_balance: part.amount }]
          account.valuation = {
            source: 'depot',
            availability: 'available',
            linked: true,
            as_of: at.slice(0, 10),
            fetched_at: at,
            broker_read_at: null,
            quoted_at: null,
            stale_reasons: [],
          }
        }
      }
      connection.error_code = null
      return send(response, 200, {
        authorization_url: `${appOrigin}/${String(body.locale)}/connections?depot=connected`,
      })
    }
    if (action === 'portfolios') {
      const portfolio = portfolios[connection.client_id]
      return send(response, 200, page(portfolio ? [portfolio] : []))
    }
    if (action === 'sync') {
      if (connection.retry_at) {
        return problem(response, 429, 'depot_rate_limited', { retry_at: connection.retry_at })
      }
      return send(response, 202)
    }
    state.depots = state.depots.filter((entry) => entry !== connection)
    for (const link of connection.links) {
      const account = state.accounts.find((entry) => entry.id === link.account_id)
      if (account?.valuation) account.valuation.linked = false
    }
    return send(response, 204)
  }
  if (resource === 'household-people' && action === 'picture') {
    const person = state.household?.people?.find((p) => p.id === item)
    if (!person) return problem(response, 404, 'not_found')
    if (method === 'DELETE') delete person.picture_id
    else person.picture_id = id(counter++)
    return send(response, 204)
  }
  if (
    resource === 'household-person-pictures' ||
    resource === 'bank-logos' ||
    resource === 'account-pictures'
  ) {
    response.writeHead(200, { 'Content-Type': 'image/png', 'Cache-Control': 'no-store' })
    return response.end(item === brokenLogo ? 'no picture' : logo)
  }

  if (resource === 'bank-countries') return send(response, 200, page(['FR', 'AT', 'DE']))

  if (resource === 'banks') {
    const country = url.searchParams.get('country')
    if (country !== 'DE')
      return send(response, 200, page(country === 'AT' ? [{ name: 'Alpenbank', country }] : []))
    const cursor = url.searchParams.get('cursor')
    const start = cursor ? Number(cursor.slice(-12)) : 0
    const end = start + Number(url.searchParams.get('limit') ?? 50)
    return send(response, 200, {
      items: germanBanks.slice(start, end),
      next_cursor: end < germanBanks.length ? id(end) : null,
    })
  }

  if (resource === 'bank-connections') {
    if (!item) {
      if (method === 'GET') return send(response, 200, page(state.connections))
      const connection = {
        id: id(counter++),
        bank_name: String(body.bank_name),
        bank_country: String(body.bank_country),
        logo_id: logoOf(body.bank_name).logo_id ?? null,
        state: 'pending' as const,
        consent_expires_at: null,
        last_synced_at: null,
        last_run: null,
        next_sync_possible_at: null,
        next_scheduled_sync_at: null,
      }
      state.connections.push(connection)
      return send(response, 201, connection)
    }
    const connection = state.connections.find((entry) => entry.id === item)
    if (!connection) return problem(response, 404, 'not_found')
    if (action === 'authorize') {
      // The bank is not part of the test: its page is the return to the app.
      return send(response, 200, {
        authorization_url: `${appOrigin}/${String(body.locale)}/connections?result=connected`,
      })
    }
    if (action === 'sync') {
      if (limited) {
        connection.next_sync_possible_at = limited
        return problem(response, 429, 'sync_limit_reached', { retry_at: limited })
      }
      return send(response, 202)
    }
    state.connections = state.connections.filter((entry) => entry !== connection)
    return send(response, 204)
  }

  return problem(response, 404, 'not_found')
}).listen(port, '127.0.0.1', () => {
  console.log(`Mock API on ${self}`)
})
