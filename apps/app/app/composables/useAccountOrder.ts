// SPDX-License-Identifier: Elastic-2.0
import type { Account, Schemas } from '@cashflut/api-client'
import { useMutation, useQueryCache } from '@pinia/colada'

export type Layout = Schemas['AccountArrangement']
export type Preferences = Schemas['AccountArrangements']
type Bucket = NonNullable<Schemas['AccountGroup']['bucket']>
const buckets: Bucket[] = ['daily', 'savings', 'investments', 'loans', 'other']
const bucketOf: Record<Account['kind'], Bucket> = {
  current: 'daily',
  card: 'daily',
  cash: 'daily',
  savings: 'savings',
  fixed_term: 'savings',
  depot: 'investments',
  loan: 'loans',
  other: 'other',
}

export function signedBalance(account: Account, value: string) {
  return account.kind === 'loan' && !value.startsWith('-') && /[1-9]/.test(value) ? '-' + value : value
}

// Balance allows four fractional digits. Keep that scale even for sums beyond Number.MAX_SAFE_INTEGER.
function units(value: string) {
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(4, '0'))
}
function decimal(value: bigint) {
  const digits = (value < 0n ? -value : value).toString().padStart(5, '0')
  return (value < 0n ? '-' : '') + digits.slice(0, -4) + '.' + digits.slice(-4)
}
export function totals(items: Account[], reportEUR = false) {
  const sums = new Map<string, bigint>()
  let incomplete = false
  for (const account of items) {
    if (!account.balances.length) incomplete = true
    for (const { currency, balance, state } of account.balances) {
      if (state === 'missing' || account.valuation?.availability === 'stale') incomplete = true
      if (!balance || currency === 'XXX' || (reportEUR && !balance.amount_eur)) {
        incomplete = true
        continue
      }
      const code = reportEUR ? 'EUR' : currency
      sums.set(
        code,
        (sums.get(code) ?? 0n) +
          units(signedBalance(account, reportEUR ? balance.amount_eur! : balance.amount)),
      )
    }
  }
  return {
    incomplete,
    amounts: [...sums]
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([currency, value]) => ({ currency, value: decimal(value) })),
  }
}

function first(a: Account) {
  return a.balances
    .filter((b) => b.balance && b.currency !== 'XXX')
    .sort((x, y) => x.currency.localeCompare(y.currency))[0]
}
function compareAmount(a: Account, b: Account) {
  const x = first(a),
    y = first(b)
  if (!x?.balance || !y?.balance) return x ? -1 : y ? 1 : 0
  const diff = units(signedBalance(b, y.balance.amount)) - units(signedBalance(a, x.balance.amount))
  return x.currency.localeCompare(y.currency) || (diff > 0n ? 1 : diff < 0n ? -1 : 0)
}

export function groupAccounts(
  items: Account[],
  settings: Preferences,
  label: (key: string) => string,
  locale: string,
) {
  const { selected, sort } = settings
  const custom = settings.arrangements.find((a) => a.id === selected)
  const groups: { id: string; name: string; bucket?: Bucket; items: Account[] }[] = []
  const remaining = new Map(items.map((a) => [a.id, a]))
  const names = new Intl.Collator(locale)
  const compare = (a: Account, b: Account) => names.compare(a.name, b.name) || a.id.localeCompare(b.id)
  function take(ids: string[]) {
    return ids.flatMap((id) => {
      const a = remaining.get(id)
      remaining.delete(id)
      return a ? [a] : []
    })
  }
  if (custom) {
    for (const g of custom.groups)
      groups.push({ id: g.id, name: g.name, bucket: g.bucket, items: take(g.accounts) })
    groups.push({ id: 'unsorted', name: label('unsorted'), items: take(custom.unsorted) })
  } else if (selected === 'kind') {
    for (const bucket of buckets) groups.push({ id: bucket, bucket, name: label(bucket), items: [] })
  } else if (selected === 'space') {
    for (const id of ['personal', 'household']) groups.push({ id, name: label(id), items: [] })
  } else {
    const banks = new Map<string, string>()
    for (const { institution: b } of items)
      if (b) banks.set(b.country + ':' + b.name, b.name + ' · ' + b.country)
    for (const [id, name] of [...banks].sort((a, b) => names.compare(a[1], b[1])))
      groups.push({ id, name, items: [] })
    groups.push({ id: 'unknown', name: label('unknown'), items: [] })
  }
  const byId = new Map(groups.map((g) => [g.id, g]))
  const byKind = new Map(groups.filter((g) => g.bucket).map((g) => [g.bucket, g]))
  for (const a of [...remaining.values()].sort(compare)) {
    const b = a.institution
    const target =
      selected === 'space'
        ? byId.get(a.space.kind)
        : selected === 'bank'
          ? byId.get(b ? b.country + ':' + b.name : 'unknown')
          : byKind.get(bucketOf[a.kind])
    ;(target ?? byId.get('unsorted'))?.items.push(a)
  }
  if (sort !== 'manual')
    for (const g of groups)
      g.items.sort((a, b) => (sort === 'amount' ? compareAmount(a, b) : 0) || compare(a, b))
  return groups
}

export function orderedRows<T extends { id: string }>(rows: T[], ids: string[]) {
  const rank = new Map(ids.map((id, i) => [id, i]))
  return [...rows].sort((a, b) => (rank.get(a.id) ?? ids.length) - (rank.get(b.id) ?? ids.length))
}

export function useAccountOrder() {
  const { t, locale } = useI18n()
  const accounts = useAccountsQuery()
  const preferences = useAccountArrangementsQuery()
  const items = computed(() => accounts.data.value?.items ?? [])
  const settings = computed(() => preferences.data.value)
  const groups = computed(() =>
    settings.value
      ? groupAccounts(items.value, settings.value, (key) => t(`arrange.${key}`), locale.value)
      : [],
  )
  const order = computed(() => groups.value.flatMap((g) => g.items.map((a) => a.id)))
  return { accounts, preferences, items, settings, groups, order }
}

export function useSaveLayout() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  return useMutation({
    mutation: async (value: Preferences) => body(await $api.PUT('/v1/account-arrangements', { body: value })),
    onSuccess: async () => {
      await cache.invalidateQueries({ key: ['accounts', 'arrangements'] })
    },
  })
}
