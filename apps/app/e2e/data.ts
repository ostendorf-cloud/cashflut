// SPDX-License-Identifier: Elastic-2.0

// Invented demo data for the mock API. No person, bank or number here is real.
import type { Schemas } from '../../../packages/api-client/src/index.ts'

export const id = (n: number) => `01970000-0000-7000-8000-${String(n).padStart(12, '0')}`

export const alex: Schemas['Person'] = { user_id: id(1), name: 'Alex', email: 'alex@example.com' }
export const sam: Schemas['Person'] = { user_id: id(2), name: 'Sam', email: 'sam@example.com' }

export const personalSpace = { id: id(10), kind: 'personal', name: 'Personal' } as const
export const householdSpace = { id: id(11), kind: 'household', name: 'Home' } as const
// A household has the id of its space.
export const householdId = id(11)

/** The invented logo of the demo bank, and one that the mock answers with bytes that are no picture. */
export const demoLogo = id(900)
export const brokenLogo = id(901)

export interface State {
  household: Schemas['Household'] | null
  invitations: Schemas['Invitation'][]
  received: Schemas['ReceivedInvitation'][]
  accounts: Schemas['Account'][]
  transactions: Schemas['Transaction'][]
  pending: Schemas['PendingTransaction'][]
  applications: Schemas['BankApplication'][]
  connections: Schemas['BankConnection'][]
  depots: Schemas['DepotConnection'][]
  imports: (Schemas['Import'] & { account_id: string })[]
  categories: Schemas['Category'][]
  budgets: Schemas['Budget'][]
  goals: Schemas['Goal'][]
  /** Without what they cost: the mock adds that up from the transactions. */
  projects: Schemas['Project'][]
  rules: Schemas['CategoryRule'][]
  contracts: Schemas['Contract'][]
  suggestions: Schemas['ContractSuggestion'][]
  rejections: (Schemas['ContractRejection'] & { suggestion: Schemas['ContractSuggestion'] })[]
  ai: Schemas['AiStatus']
  pushSettings: Schemas['PushSettings']
  conversations: Schemas['ConversationDetail'][]
  taxMarks: Schemas['TaxMark'][]
  taxKinds: Schemas['TaxKind'][]
  /** False for an installation without a file store. */
  files: boolean
  documents: (Schemas['ContractDocument'] & { contract_id: string })[]
  interestTax: Record<string, Schemas['InterestTaxSettings']>
  interestTerms: Record<string, Schemas['InterestTerm'][]>
  interestSuggestions: Record<string, Schemas['InterestSuggestion'] | null>
  /** Optional forecast interest and returning deposits for interest scenarios. */
  forecastInterest: boolean
}

type Seeded = [n: number, key: string, kind: Schemas['CategoryKind'], parent?: number]

// A part of the starting set, the same in both spaces.
const starting: Seeded[] = [
  [1, 'income', 'income'],
  [2, 'living', 'spending'],
  [3, 'living.groceries', 'spending', 2],
  [4, 'mobility', 'spending'],
  [5, 'health', 'spending'],
  [6, 'transfers', 'transfer'],
  [7, 'living.food_delivery', 'spending', 2],
  [8, 'gifts', 'spending'],
  [9, 'donations', 'spending'],
]

/** The id of a category of the starting set in a space. */
export const categoryId = (space: string, n: number) => id((space === personalSpace.id ? 200 : 300) + n)

const starterMarks: Record<number, Pick<Schemas['Category'], 'icon' | 'color'>> = {
  1: { icon: 'banknote', color: 'green' },
  2: { icon: 'cart', color: 'orange' },
  4: { icon: 'bike', color: 'teal' },
  5: { icon: 'heart', color: 'pink' },
  6: { icon: 'landmark', color: 'slate' },
  8: { icon: 'sun', color: 'amber' },
  9: { icon: 'heart', color: 'green' },
}
function categoriesOf(space: string): Schemas['Category'][] {
  return starting.map(([n, key, kind, parent]) => ({
    ...starterMarks[parent ?? n],
    id: categoryId(space, n),
    space_id: space,
    parent_id: parent ? categoryId(space, parent) : null,
    key,
    name: null,
    kind,
  }))
}

function project(
  input: Pick<Schemas['Project'], 'id' | 'name'> & Partial<Schemas['Project']>,
): Schemas['Project'] {
  return {
    space_id: personalSpace.id,
    starts_on: null,
    ends_on: null,
    budget: null,
    budget_left: null,
    closed_at: null,
    transactions: 0,
    spent: [],
    ...input,
  }
}

function contract(
  input: Pick<Schemas['Contract'], 'id' | 'name' | 'amount' | 'next_due_on'> & Partial<Schemas['Contract']>,
): Schemas['Contract'] {
  return {
    space_id: personalSpace.id,
    account_id: id(101),
    my_amount: input.amount,
    currency: 'EUR',
    interval: 'monthly',
    notice_count: null,
    notice_unit: null,
    ends_on: null,
    renewal_months: null,
    price_note: '',
    saving: false,
    counterparty_name: input.name,
    counterparty_iban: '',
    last_charge_on: null,
    cancel_by: null,
    ended: false,
    ...input,
  }
}

function suggestion(
  input: Pick<Schemas['ContractSuggestion'], 'id' | 'name' | 'amount'> &
    Partial<Schemas['ContractSuggestion']>,
  now: number,
): Schemas['ContractSuggestion'] {
  return {
    space_id: personalSpace.id,
    account_id: id(101),
    counterparty_name: input.name,
    counterparty_iban: '',
    currency: 'EUR',
    interval: 'monthly',
    charges: 3,
    last_charge_on: day(now, -10),
    next_due_on: day(now, 20),
    unconfirmed: false,
    saving: false,
    ...input,
  }
}

const days = (now: number, n: number) => new Date(now + n * 86_400_000).toISOString()
export const day = (now: number, n: number) => days(now, n).slice(0, 10)

function account(
  now: number,
  input: Pick<Schemas['Account'], 'id' | 'name' | 'kind'> & Partial<Schemas['Account']>,
  amount: string,
): Schemas['Account'] {
  return {
    currency: 'EUR',
    iban: 'DE00123456780000000000',
    space: personalSpace,
    managed_by: alex,
    shares: [],
    my_share_percent: '100',
    unassigned_percent: '0',
    balance: { amount, as_of: day(now, 0) },
    my_balance: amount,
    balances: [
      {
        currency: input.currency ?? 'EUR',
        balance: { amount, as_of: day(now, 0) },
        my_balance: input.my_balance ?? amount,
      },
    ],
    connected: true,
    connection_state: 'active',
    synced_at: days(now, 0),
    institution: null,
    logo_id: null,
    picture_id: null,
    ...input,
  }
}

const parties = [
  ['Corner Bakery', 'Bread and rolls', '-8.40'],
  ['Green Grocer', 'Weekly shopping', '-62.15'],
  ['City Utilities', 'Electricity, contract 4711', '-84.00'],
  ['Example Employer', 'Salary', '2850.00'],
  ['Bike Workshop', 'Brake pads', '-37.90'],
  ['Public Library', 'Annual fee', '-20.00'],
] as const

// A budget of this month with its figures, one for each state the page shows.
function budget(
  now: number,
  values: Pick<Schemas['Budget'], 'id' | 'space_id' | 'category_id'> & Partial<Schemas['Budget']>,
): Schemas['Budget'] {
  const month = day(now, 0).slice(0, 7)
  return {
    category_ids: [values.category_id],
    period: 'monthly',
    currency: 'EUR',
    amount: '300.00',
    carry_over: false,
    carried: '0.00',
    available: '300.00',
    spent: '120.00',
    left: '180.00',
    expected: '250.00',
    state: 'ok',
    from: month,
    to: month,
    ...values,
  }
}

// A goal with its figures: by hand unless an account is named.
function goal(
  values: Pick<Schemas['Goal'], 'id' | 'space_id' | 'name'> & Partial<Schemas['Goal']>,
): Schemas['Goal'] {
  return {
    amount: '1500.00',
    currency: 'EUR',
    due_on: null,
    account_id: null,
    saved: '600.00',
    missing: '900.00',
    per_month: null,
    after_tax: false,
    estimated_tax: '0.00',
    interest: null,
    state: 'open',
    ...values,
  }
}

/** The German names of the accounts and the household, for the screenshots of the landing page. */
export const german: Record<string, string> = {
  'Everyday account': 'Girokonto',
  'Holiday savings': 'Urlaubskasse',
  'Joint account': 'Gemeinschaftskonto',
  'Shared card': 'Gemeinsame Karte',
  Home: 'Zuhause',
}

export function seed(now: number): State {
  const accounts = [
    account(
      now,
      {
        id: id(101),
        name: 'Everyday account',
        kind: 'current',
        bank_name: 'Reserve',
        bank_kind: 'savings',
        institution: { name: 'Demo Bank', country: 'DE' },
        logo_id: demoLogo,
        name_overridden: true,
        kind_overridden: true,
      },
      '2431.18',
    ),
    account(
      now,
      {
        id: id(102),
        name: 'Holiday savings',
        kind: 'savings',
        connected: false,
        connection_state: null,
        synced_at: null,
      },
      '8200.00',
    ),
    account(
      now,
      {
        id: id(103),
        name: 'Joint account',
        kind: 'current',
        space: householdSpace,
        shares: [
          { user_id: alex.user_id, name: 'Alex', email: alex.email, percent: '50.00' },
          { user_id: sam.user_id, name: 'Sam', email: sam.email, percent: '30.00' },
        ],
        my_share_percent: '50.00',
        unassigned_percent: '20.00',
        my_balance: '1728.39',
      },
      '3456.78',
    ),
    account(
      now,
      {
        id: id(104),
        name: 'Shared card',
        kind: 'card',
        iban: null,
        space: householdSpace,
        managed_by: sam,
        shares: [
          { user_id: alex.user_id, name: 'Alex', email: alex.email, percent: '50.00' },
          { user_id: sam.user_id, name: 'Sam', email: sam.email, percent: '50.00' },
        ],
        my_share_percent: '50.00',
        my_balance: '-60.20',
        connected: false,
        connection_state: null,
        synced_at: null,
      },
      '-120.40',
    ),
  ]
  const transactions = Array.from({ length: 60 }, (_, n): Schemas['Transaction'] => {
    const [name, purpose, amount] = parties[n % parties.length]!
    const target = accounts[n % 2 === 0 ? 0 : 2]!
    return {
      id: id(1000 + n),
      account_id: target.id,
      account_name: target.name,
      space_id: target.space.id,
      booking_date: day(now, -n),
      value_date: day(now, -n),
      amount,
      currency: 'EUR',
      counterparty_name: name,
      counterparty_iban: '',
      purpose,
      bank_code: '',
      merchant_category_code: '',
      source: 'bank',
      suggestion: null,
      tax_mark_id: null,
      project_ids: n === 1 ? [id(800)] : [],
      // The grocer is sorted by a rule, the bike shop by hand, the rest is not sorted.
      ...(name === 'Green Grocer'
        ? { category_id: categoryId(target.space.id, 3), category_source: 'rule' as const }
        : name === 'Bike Workshop'
          ? { category_id: categoryId(target.space.id, 4), category_source: 'manual' as const }
          : { category_id: null, category_source: null }),
    }
  })
  const pending = [
    [accounts[0]!, 'Night Cinema', 'Two tickets', '-24.00'],
    [accounts[2]!, 'Corner Kiosk', 'Newspaper', '-3.20'],
  ] as const
  return {
    pending: pending.map(([target, name, purpose, amount], n) => ({
      id: id(2000 + n),
      account_id: target.id,
      account_name: target.name,
      space_id: target.space.id,
      date: day(now, 0),
      amount,
      currency: 'EUR',
      counterparty_name: name,
      counterparty_iban: '',
      purpose,
    })),
    categories: [...categoriesOf(personalSpace.id), ...categoriesOf(householdSpace.id)],
    budgets: [
      budget(now, {
        id: id(600),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 3),
        category_ids: [categoryId(personalSpace.id, 3), categoryId(householdSpace.id, 3)],
        carry_over: true,
        carried: '20.00',
        available: '320.00',
        left: '200.00',
      }),
      budget(now, {
        id: id(601),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 4),
        amount: '100.00',
        available: '100.00',
        spent: '80.00',
        left: '20.00',
        expected: '130.00',
        state: 'tight',
      }),
      budget(now, {
        id: id(602),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 5),
        period: 'yearly',
        amount: '50.00',
        available: '50.00',
        spent: '62.50',
        left: '-12.50',
        expected: null,
        state: 'over',
        from: `${day(now, 0).slice(0, 4)}-01`,
      }),
      budget(now, {
        id: id(603),
        space_id: householdSpace.id,
        category_id: categoryId(householdSpace.id, 2),
        amount: '900.00',
        available: '900.00',
        spent: '410.00',
        left: '490.00',
        expected: '860.00',
      }),
    ],
    projects: [
      project({ id: id(800), name: 'Summer trip', budget: { amount: '500.00', currency: 'EUR' } }),
      project({ id: id(801), name: 'Kitchen', space_id: householdSpace.id }),
      project({ id: id(802), name: 'Old move', closed_at: new Date(now).toISOString() }),
    ],
    goals: [
      goal({
        id: id(700),
        space_id: personalSpace.id,
        name: 'Summer holiday',
        due_on: day(now, 190),
        per_month: '150.00',
      }),
      goal({
        id: id(701),
        space_id: personalSpace.id,
        name: 'Emergency fund',
        amount: '5000.00',
        account_id: id(102),
        saved: '5200.00',
        missing: '0.00',
        state: 'reached',
      }),
      goal({
        id: id(702),
        space_id: personalSpace.id,
        name: 'New bike',
        saved: null,
        missing: null,
        state: 'unlinked',
      }),
      goal({
        id: id(703),
        space_id: householdSpace.id,
        name: 'New roof',
        amount: '12000.00',
        saved: '2000.00',
        missing: '10000.00',
        due_on: day(now, 400),
        per_month: '800.00',
      }),
    ],
    rules: [
      {
        id: id(70),
        space_id: personalSpace.id,
        category_id: categoryId(personalSpace.id, 3),
        priority: 100,
        counterparty: 'Green Grocer',
        counterparty_iban: null,
        purpose: null,
        amount_min: '5.0000',
        amount_max: null,
        merchant_category_code: null,
      },
    ],
    household: { id: householdId, name: 'Home', members: [alex, sam] },
    invitations: [
      {
        id: id(30),
        email: 'kim@example.com',
        state: 'open',
        invited_by_name: 'Alex',
        expires_at: days(now, 12),
      },
      {
        id: id(31),
        email: 'sam@example.com',
        state: 'accepted',
        invited_by_name: 'Alex',
        expires_at: days(now, -3),
      },
    ],
    received: [],
    imports: [],
    documents: [
      {
        id: id(450),
        contract_id: id(400),
        name: 'contract.pdf',
        content_type: 'application/pdf',
        size_bytes: 2048,
        created_at: days(now, -30),
      },
    ],
    contracts: [
      contract({
        id: id(400),
        name: 'Phone plan',
        amount: '12.99',
        next_due_on: day(now, 0),
        ends_on: day(now, 200),
        renewal_months: 12,
        notice_count: 1,
        notice_unit: 'month',
        cancel_by: day(now, 170),
      }),
      contract({
        id: id(401),
        name: 'Home internet',
        amount: '40.00',
        my_amount: '20.00',
        next_due_on: day(now, 45),
        space_id: householdSpace.id,
        account_id: id(103),
      }),
      contract({
        id: id(402),
        name: 'Old gym',
        amount: '30.00',
        next_due_on: day(now, -40),
        ends_on: day(now, -50),
        ended: true,
      }),
    ],
    suggestions: [
      suggestion({ id: id(500), name: 'Streaming Box', amount: '9.99' }, now),
      suggestion(
        {
          id: id(501),
          name: 'Bike Insurance',
          amount: '99.00',
          interval: 'yearly',
          charges: 2,
          unconfirmed: true,
        },
        now,
      ),
    ],
    rejections: [],
    conversations: [],
    taxMarks: [],
    taxKinds: [],
    files: true,
    pushSettings: {
      consent_ending: true,
      sync_failing: true,
      unusual_charge: true,
      double_charge: true,
      low_leftover: true,
      notice_date: true,
      deposit_ending: true,
      offer_ending: true,
      low_leftover_below: '0',
    },
    interestTax: {},
    interestTerms: {},
    interestSuggestions: {},
    forecastInterest: false,
    ai: {
      available: true,
      model: 'example-model',
      tokens_used: 50_000,
      daily_tokens: 200_000,
      spaces: [
        { space_id: personalSpace.id, enabled: false },
        { space_id: householdSpace.id, enabled: false },
      ],
    },
    accounts,
    transactions,
    applications: [
      {
        id: id(40),
        provider: 'enablebanking',
        name: 'Enable Banking',
        connection_count: 1,
        application_id: '00000000-aaaa-4bbb-8ccc-000000000000',
        created_at: days(now, -30),
      },
    ],
    depots: [],
    connections: [
      {
        id: id(50),
        bank_name: 'Demo Bank',
        bank_country: 'DE',
        logo_id: demoLogo,
        state: 'active',
        consent_expires_at: days(now, 80),
        last_synced_at: days(now, 0),
        last_run: { state: 'succeeded', error_code: null, inserted: 3, finished_at: days(now, 0) },
        next_sync_possible_at: null,
        next_scheduled_sync_at: days(now, 0.25),
      },
      {
        id: id(51),
        bank_name: 'Sample Savings Bank',
        bank_country: 'DE',
        logo_id: null,
        state: 'expired',
        consent_expires_at: days(now, -2),
        last_synced_at: days(now, -3),
        last_run: { state: 'failed', error_code: 'consent_expired', inserted: 0, finished_at: days(now, -2) },
        next_sync_possible_at: null,
        next_scheduled_sync_at: null,
      },
    ],
  }
}

const cents = (value: number) =>
  (value < 0 ? '-' : '') + String(Math.abs(value)).padStart(3, '0').replace(/(..)$/, '.$1')

function monthBefore(month: string, n: number): string {
  const [year = 0, number = 1] = month.split('-').map(Number)
  return new Date(Date.UTC(year, number - 1 - n, 1)).toISOString().slice(0, 7)
}

type Entry = [space: number[], cents: number]

function categorySums(view: 'person' | 'household', [ids, spent]: Entry): Schemas['StatisticsSubcategory'] {
  const spaces = view === 'person' ? [personalSpace.id, householdSpace.id] : [householdSpace.id]
  return {
    category_ids: ids.flatMap((n) => spaces.map((space) => categoryId(space, n))),
    spent: cents(spent),
    previous_month: cents(Math.round(spent * 0.9)),
    same_month_last_year: cents(Math.round(spent * 1.1)),
    average: cents(Math.round(spent * 0.95)),
  }
}

/** Invented figures of a month and the 12 before it. The household has a part of those of a person. */
export function statisticsOf(view: 'person' | 'household', month: string): Schemas['Statistics'] {
  const part = view === 'person' ? 1 : 0.6
  const scaled = (value: number) => Math.round(value * part)
  const months = Array.from({ length: 13 }, (_, n) => {
    const back = 12 - n
    const income = scaled(285_000 + ((back * 7) % 5) * 4_000)
    const spending = scaled(190_000 + ((back * 11) % 7) * 9_000)
    return {
      month: monthBefore(month, back),
      income: cents(income),
      spending: cents(spending),
      remaining: cents(income - spending),
      saved: cents(scaled(30_000)),
      savings_rate: (((income - spending) * 100) / income).toFixed(1),
    }
  })
  const living = categorySums(view, [[2], scaled(62_400)])
  return {
    view,
    month,
    currencies: [
      {
        currency: 'EUR',
        months,
        average_months: 12,
        categories: [
          { ...living, subcategories: [categorySums(view, [[3], scaled(48_215)])] },
          { ...categorySums(view, [[4], scaled(21_730)]), subcategories: [] },
          { ...categorySums(view, [[5], scaled(6_200)]), subcategories: [] },
          { ...categorySums(view, [[], scaled(3_150)]), previous_month: null, subcategories: [] },
        ],
        counterparties: [],
        balances: Array.from({ length: 13 }, (_, n) => ({
          month: monthBefore(month, 12 - n),
          amount: cents(scaled(640_000 + n * 21_000 + ((n * 5) % 3) * 30_000)),
          computed: n < 5,
          accounts_missing: n < 2 ? 1 : 0,
        })),
      },
    ],
  }
}

const liquid = ['current', 'savings', 'cash', 'card']

/**
 * The two annual payments offset each other over the year but fall in different months.
 */
export function forecastOf(
  view: 'person' | 'household',
  today: string,
  accounts: Schemas['Account'][],
  goals: Schemas['Goal'][],
  withInterest = false,
): Schemas['Forecast'] {
  const seen = accounts.filter(
    (entry) => liquid.includes(entry.kind) && (view === 'person' || entry.space.kind === 'household'),
  )
  const space = view === 'person' ? personalSpace.id : householdSpace.id
  const currencies = [...new Set(seen.map((entry) => entry.currency))].sort()
  return {
    view,
    today,
    currencies: currencies.map((currency) => {
      const own = seen.filter((entry) => entry.currency === currency)
      const balances = own.map((entry) =>
        view === 'person' ? entry.my_balance : (entry.balance?.amount ?? null),
      )
      const known = balances.filter((value): value is string => value !== null)
      const balance = known.reduce((total, value) => total + Math.round(Number(value) * 100), 0)
      const need = goals
        .filter((entry) => entry.space_id === space && entry.currency === currency)
        .reduce((total, entry) => total + Math.round(Number(entry.per_month ?? 0) * 100), 0)
      const spending = view === 'person' ? 188_000 : 200_000
      const usual = 185_000 - spending - 10_000
      const left = usual + 100_000 - 35_000
      const schedule: Schemas['ForecastPayment'][] = []
      let amount = balance
      return {
        currency,
        balance: known.length ? cents(balance) : null,
        accounts_missing: balances.length - known.length,
        full_months: 12,
        receipts_per_month: '1000.00',
        schedule,
        usual: {
          costs: '350.00',
          income: '1850.00',
          spending: cents(spending),
          saved: '200.00',
          moved: '-100.00',
          contracts: '450.00',
        },
        months: Array.from({ length: 13 }, (_, n) => {
          const month = monthBefore(today.slice(0, 7), -n)
          const receipts = n ? 99_000 + (n === 4 ? 12_000 : 0) : 0
          const contracts = n ? 44_000 + (n === 2 ? 12_000 : 0) : 0
          if (n) {
            schedule.push(
              { name: 'Rent', amount: '340.00', income: false, due_on: month + '-01' },
              { name: 'Savings plan', amount: '100.00', income: false, due_on: month + '-03' },
              { name: 'Monthly salary', amount: '990.00', income: true, due_on: month + '-25' },
            )
            if (n === 2 || n === 4)
              schedule.push({
                name: n === 2 ? 'Annual insurance' : 'Annual bonus',
                amount: '120.00',
                income: n === 4,
                infrequent: true,
                due_on: month + '-15',
              })
            amount += usual - 20_000 + receipts - contracts
          }
          if (withInterest) amount += 1699 + (n === 3 ? 500_000 : 0)
          const range = Math.round(Math.sqrt(n + 0.5) * 15_000)
          return {
            month,
            amount: cents(amount),
            low: cents(amount - range),
            high: cents(amount + range),
            receipts: cents(receipts),
            contracts: cents(contracts),
            after_tax: false,
            estimated_tax: '0.00',
            interest: withInterest ? '16.99' : '0.00',
            deposits: withInterest && n === 3 ? '5000.00' : '0.00',
          }
        }),
        after_tax: false,
        estimated_tax: '0.00',
        interest: withInterest ? '220.87' : null,
        left_per_month: cents(left),
        goals_per_month: need ? cents(need) : null,
        goals_state: need ? (need <= left ? 'enough' : 'short') : null,
      }
    }),
  }
}

/**
 * The net worth of the accounts as they are now. The months before the chosen one are invented: each
 * is a step below the one after it, and the first two leave one account out.
 */
export function netWorthOf(
  view: 'person' | 'household',
  month: string,
  accounts: Schemas['Account'][],
  all = false,
): Schemas['NetWorth'] {
  const length = all ? 25 : 13
  const seen = accounts.filter((entry) => view === 'person' || entry.space.kind === 'household')
  const counted = seen.map((entry) => {
    const balance = view === 'person' ? entry.my_balance : (entry.balance?.amount ?? null)
    const value = balance === null ? null : Math.round(Number(balance) * 100)
    return { entry, value: value === null ? null : entry.kind === 'loan' ? -Math.abs(value) : value }
  })
  const currencies = [...new Set(seen.map((entry) => entry.currency))].sort()
  return {
    view,
    month,
    currencies: currencies.map((currency) => {
      const own = counted.filter((item) => item.entry.currency === currency)
      const sum = (keep: (value: number) => boolean) =>
        own.reduce((total, item) => total + (item.value !== null && keep(item.value) ? item.value : 0), 0)
      const assets = sum((value) => value > 0)
      const debts = sum((value) => value < 0)
      return {
        currency,
        composition: [...new Set(own.map((o) => o.entry.kind))].map((kind) => {
          const group = own.filter((o) => o.entry.kind === kind)
          return {
            kind,
            count: group.length,
            amount: group.every((o) => o.value !== null)
              ? cents(group.reduce((sum, o) => sum + (o.value ?? 0), 0))
              : undefined,
          }
        }),
        months: Array.from({ length }, (_, n) => {
          const step = (length - 1 - n) * 10_000
          return {
            month: monthBefore(month, length - 1 - n),
            amount: cents(assets + debts - step),
            change: n >= 3 ? '100.00' : undefined,
            year_change: n >= 14 ? '1200.00' : undefined,
            assets: cents(assets - step),
            debts: cents(debts),
            computed: n < 5,
            accounts_missing: n < 2 ? 1 : 0,
          }
        }),
        accounts: own.map(({ entry, value }, i) => ({
          change: value === null ? undefined : i === 0 ? '100.00' : '0.00',
          id: entry.id,
          name: entry.name,
          kind: entry.kind,
          amount: value === null ? null : cents(value),
          computed: false,
          valuation: entry.valuation,
        })),
        accounts_missing: own.filter((item) => item.value === null).length,
        accounts_stale: own.filter((item) => item.entry.valuation?.availability === 'stale').length,
      }
    }),
  }
}

/** The portfolio behind each depot connection of the tests, by the client ID. */
export const portfolios: Record<string, Schemas['DepotPortfolio']> = {
  'client-tr': {
    id: 'aaaaaaaaaaaaaaaaaaaaaaaa',
    name: 'Trade Republic',
    currency: 'EUR',
    brokers: ['traderepublic'],
    parts: [
      part({ id: 'securities', type: 'securities', amount: '100.0000', positions: 2 }),
      part({ id: 'cash:1', name: 'Reference account', amount: '50.0000', excluded_by_default: true }),
    ],
  },
  'client-sc': {
    id: 'bbbbbbbbbbbbbbbbbbbbbbbb',
    name: 'Scalable Capital',
    currency: 'EUR',
    brokers: ['scalablecapital'],
    parts: [
      part({ id: 'securities', type: 'securities', amount: '200.0000', positions: 1 }),
      part({ id: 'cash:2', amount: '40.0000' }),
      part({ id: 'cash:3', name: 'Tagesgeld', sub_account: 'Other Positions', amount: '30.0000' }),
      part({ id: 'cash:4', name: 'Locked', amount: null }),
    ],
  },
}

function part(values: Partial<Schemas['DepotPart']>): Schemas['DepotPart'] {
  return {
    id: '',
    type: 'cash',
    name: '',
    sub_account: '',
    currency: 'EUR',
    amount: null,
    positions: 0,
    excluded_by_default: false,
    linked_account_id: null,
    ...values,
  }
}

/** The positions of every depot that takes its value from Parqet. */
export const positions: Schemas['DepotPosition'][] = [
  {
    id: id(900),
    name: 'Example Corporation',
    isin: 'US0000000002',
    currency: 'EUR',
    quote_currency: 'USD',
    shares: '1.2345678',
    purchase_price: '50',
    current_price: '48.801012',
    value: '60.25',
    gain: '-1.48',
    quoted_at: '2026-01-15T08:00:00Z',
  },
  {
    id: id(901),
    name: 'Example Fund',
    isin: null,
    currency: 'EUR',
    quote_currency: null,
    shares: null,
    purchase_price: null,
    current_price: null,
    value: '39.75',
    gain: null,
    quoted_at: null,
  },
]

/** Three accounts by hand that a depot connection can give the value of. */
export function depotAccounts(now: number): Schemas['Account'][] {
  const free = { iban: null, connected: false, connection_state: null, synced_at: null }
  return [
    account(now, { id: id(111), name: 'Trade Republic Depot', kind: 'depot', ...free }, '90.00'),
    account(now, { id: id(112), name: 'Scalable Depot', kind: 'depot', ...free }, '190.00'),
    account(now, { id: id(113), name: 'Scalable Verrechnungskonto', kind: 'current', ...free }, '35.00'),
  ]
}

/** The answer to any question: groceries of two months with the figures a server filled in. */
export function answeredQuestion(n: number, question: string): Schemas['ConversationQuestion'] {
  const month = new Date().toISOString().slice(0, 7)
  const groceries = [categoryId(personalSpace.id, 3)]
  const figure = (amount: string) => ({ amount, compared: null, difference: null, change_percent: null })
  return {
    id: id(n),
    question,
    state: 'answered',
    error_code: null,
    created_at: new Date().toISOString(),
    answer: [
      { kind: 'text', value: 'You spent ' },
      { kind: 'amount', value: '412.30', currency: 'EUR' },
      { kind: 'text', value: ' on ' },
      { kind: 'category', value: 'Groceries', category_ids: groceries },
      { kind: 'text', value: ' in ' },
      { kind: 'month', value: month },
      { kind: 'text', value: '.' },
    ],
    queries: [
      {
        tool: 'category_sums',
        view: 'person',
        from: month,
        to: month,
        compare_from: '',
        compare_to: '',
        category_ids: groceries,
        text: '',
        space_id: null,
        truncated: false,
        totals: [],
        categories: [
          { currency: 'EUR', side: 'spending', is_main: false, category_ids: groceries, ...figure('412.30') },
        ],
        contracts: [],
        contract_totals: [],
        transactions: [],
        search_totals: [],
      },
    ],
  }
}

/** German examples for the report captures. Keep the default fixtures for the browser tests. */
export function reportExamples(state: State, now: number, carry: boolean) {
  const space_id = personalSpace.id
  const category = (n: number) => categoryId(space_id, n)
  const shared = (manager: Schemas['Person'], my_balance: string) => ({
    space: { ...householdSpace, name: 'Zuhause' },
    managed_by: manager,
    my_balance,
    my_share_percent: '50.00',
    shares: [alex, sam].map((member) => ({ ...member, percent: '50.00' })),
  })
  const bank = { name: 'Demo Bank', country: 'DE' }
  const savings = { name: 'Sample Sparkasse', country: 'DE' }
  state.accounts = [
    account(now, { id: id(101), name: 'Girokonto', kind: 'current', institution: bank }, '1234.56'),
    account(now, { id: id(102), name: 'Tagesgeld', kind: 'savings', institution: savings }, '5000.00'),
    account(
      now,
      {
        id: id(103),
        name: 'Haushaltskonto',
        kind: 'current',
        institution: { name: 'Gemeinschaftsbank', country: 'DE' },
        ...shared(alex, '446.40'),
      },
      '892.80',
    ),
    account(
      now,
      { id: id(104), name: 'Rücklage', kind: 'savings', institution: savings, ...shared(sam, '730.00') },
      '1460.00',
    ),
    account(now, { id: id(105), name: 'Urlaub', kind: 'savings', institution: bank }, '3120.00'),
    account(now, { id: id(106), name: 'Autokredit', kind: 'loan', institution: savings }, '4300.00'),
    account(
      now,
      {
        id: id(107),
        name: 'Depot Altersvorsorge',
        kind: 'depot',
        institution: { name: 'Parqet', country: 'DE' },
      },
      '11402.10',
    ),
    account(
      now,
      { id: id(108), name: 'Depot Spielgeld', kind: 'depot', institution: { name: 'Parqet', country: 'DE' } },
      '415.32',
    ),
  ]
  const [trip, fund, bike] = state.goals
  Object.assign(trip!, {
    name: 'Sommerurlaub',
    interest: '45.00',
    after_tax: true,
    estimated_tax: '15.00',
    account_id: id(105),
    amount: '5000.00',
    saved: '3120.00',
    missing: '1880.00',
    per_month: '275.00',
    due_on: '2027-07-08',
  })
  Object.assign(fund!, { name: 'Notgroschen', saved: '5000.00' })
  Object.assign(bike!, { name: 'Neues Fahrrad' })
  for (const space of [personalSpace, householdSpace]) {
    for (const [n, name, icon, color] of [
      [10, 'Wohnen', 'house', 'blue'],
      [11, 'Freizeit', 'sun', 'amber'],
      [12, 'Energie', 'zap', 'violet'],
      [13, 'Lebensmittel', 'cart', 'orange'],
    ] as const) {
      state.categories.push({
        id: categoryId(space.id, n),
        space_id: space.id,
        key: null,
        name,
        kind: 'spending',
        parent_id: null,
        icon,
        color,
      })
    }
  }
  const month = day(now, 0).slice(0, 7)
  const yearStart = month.slice(0, 4) + '-01'
  const history = Array.from({ length: 13 }, (_, n) =>
    reportBookings(state, 'person', monthBefore(month, n)),
  ).flat()
  state.transactions = history.map((row) => row.transaction)
  const housing = history
    .filter((row) => row.category === 10 && row.transaction.booking_date >= yearStart)
    .reduce((spent, row) => spent - row.counted, 0)
  state.budgets = [
    ...(
      [
        [13, '450.00', '412.30', '37.70', '445.00', 'tight'],
        [4, '200.00', '217.30', '-17.30', '217.30', 'over'],
        [11, '170.00', '162.40', '7.60', '168.00', 'tight'],
        [5, '80.00', '62.00', '18.00', '62.00', 'ok'],
        [10, '12000.00', cents(housing), cents(1200000 - housing), null, 'ok'],
      ] as const
    ).map(([n, amount, spent, left, expected, status], i) =>
      budget(now, {
        id: id(610 + i),
        category_id: category(n),
        category_ids: [category(n), categoryId(householdSpace.id, n)],
        space_id,
        period: n === 10 ? 'yearly' : 'monthly',
        from: n === 10 ? yearStart : month,
        carry_over: n === 13,
        amount: carry && n === 13 ? '430.00' : amount,
        carried: carry && n === 13 ? '20.00' : '0.00',
        available: amount,
        spent,
        left,
        expected,
        state: status,
      }),
    ),
    ...state.budgets.filter((b) => b.space_id !== space_id),
  ]
}

const spending = [
  [10, 98000, 'Hausverwaltung'],
  [13, 41230, 'Supermarkt'],
  [4, 21730, 'Verkehrsbetriebe'],
  [11, 16240, 'Sportverein'],
  [12, 8400, 'Stadtwerke'],
  [5, 6200, 'Buchhandlung'],
  [8, 3040, 'Bäckerei'],
] as const

// The joint account is shared equally. Keep its amounts even down to the cent.
function reportBookings(state: State, view: 'person' | 'household', month: string) {
  const running = day(Date.now(), 0).slice(0, 7)
  const offset = (value: string) => Number(value.slice(0, 4)) * 12 + Number(value.slice(5))
  const back = offset(running) - offset(month)
  const rows = [
    ...spending.map(([category, value, name], index) => ({
      category,
      value:
        back === 1
          ? -[98000, 36800, 20100, 23500, 8400, 18200, 16000][index]!
          : -value - ((back * 137) % 2000),
      name,
      side: 'spending',
    })),
    {
      category: 0,
      value: back === 1 ? 290000 : 296500 + ((back * 317) % 10000),
      name: 'Gehalt',
      side: 'income',
    },
    { category: 0, value: -30000, name: 'Sparplan', side: 'saved' },
  ]
  return rows.flatMap(({ category, value, name, side }, index) => {
    const half = Math.trunc((value * 3) / 10)
    return [state.accounts[0]!, state.accounts[2]!].flatMap((account, i) => {
      if (!i && view === 'household') return []
      const full = i ? half * 2 : value - half
      const counted = i && view === 'person' ? half : full
      const date = month + '-01'
      const transaction: Schemas['Transaction'] = {
        ...state.transactions[0]!,
        id: id(offset(month) * 100 + index * 2 + i),
        account_id: account.id,
        account_name: account.name,
        space_id: account.space.id,
        booking_date: date,
        value_date: date,
        amount: cents(full),
        counterparty_name: name,
        purpose: name,
        category_id: category ? categoryId(account.space.id, category) : null,
        category_source: category ? 'manual' : null,
      }
      return [{ transaction, counted_amount: cents(counted), counted, category, side }]
    })
  })
}

export function reportStatistics(state: State, view: 'person' | 'household', month: string) {
  const figures = statisticsOf(view, month)
  const currency = figures.currencies[0]!
  const history = currency.months.map((m) => reportBookings(state, view, m.month))
  const current = history.at(-1)!
  if (!state.transactions.some((t) => t.booking_date.startsWith(month))) {
    state.transactions.push(...reportBookings(state, 'person', month).map((row) => row.transaction))
  }
  const sum = (rows: typeof current) => rows.reduce((total, row) => total + row.counted, 0)
  currency.months.forEach((m, index) => {
    const rows = history[index]!
    const total = (side: string) => sum(rows.filter((r) => r.side === side))
    const income = total('income')
    const remaining = income + total('spending')
    Object.assign(m, {
      income: cents(income),
      spending: cents(-total('spending')),
      saved: cents(-total('saved')),
      remaining: cents(remaining),
      savings_rate: ((remaining * 100) / income).toFixed(1),
    })
  })
  currency.categories = spending.map(([category]) => {
    const payments = (rows: typeof current) => rows.filter((r) => r.category === category)
    const totals = history.map((rows) => -sum(payments(rows)))
    return {
      category_ids: payments(current).map((r) => r.transaction.category_id!),
      spent: cents(totals[12]!),
      previous_month: cents(totals[11]!),
      same_month_last_year: cents(totals[0]!),
      average: cents(Math.round(totals.slice(0, 12).reduce((a, b) => a + b, 0) / 12)),
      subcategories: [],
    }
  })
  currency.recipients = spending.slice(0, 3).map(([category, , name]) => {
    const rows = current.filter((r) => r.category === category)
    return {
      name,
      side: 'spending',
      transaction_id: rows[0]!.transaction.id,
      category_id: rows[0]!.transaction.category_id ?? undefined,
      count: rows.length,
      total: cents(sum(rows)),
    }
  })
  return figures
}

export function reportList(state: State, view: 'person' | 'household', query: URLSearchParams) {
  const categories = query.getAll('category_id')
  const figure = query.get('figure')
  const from = query.get('from')!
  const to = query.get('to')!
  const items = []
  for (let n = 0; n < 120; n++) {
    const month = monthBefore(to, n)
    if (month < from) break
    for (const { transaction, counted_amount, side } of reportBookings(state, view, month)) {
      if (figure !== side && figure !== 'after_saving' && !(figure === 'remaining' && side !== 'saved'))
        continue
      if (categories.length && !categories.includes(transaction.category_id ?? '')) continue
      if (query.has('account_id') && query.get('account_id') !== transaction.account_id) continue
      if (query.has('space_id') && query.get('space_id') !== transaction.space_id) continue
      if (query.has('unsorted') && transaction.category_id) continue
      if (query.has('counterparty') && query.get('counterparty') !== transaction.counterparty_name) continue
      items.push({ transaction, counted_amount })
    }
  }
  return items
}
