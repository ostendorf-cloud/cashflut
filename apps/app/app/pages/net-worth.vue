<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  WalletCards,
  PiggyBank,
  CalendarClock,
  CreditCard,
  HandCoins,
  Banknote,
  ChartLine,
  Landmark,
} from '@lucide/vue'
const kindTones = {
  current: 'blue',
  savings: 'teal',
  fixed_term: 'indigo',
  card: 'red',
  loan: 'amber',
  cash: 'green',
  depot: 'violet',
  other: 'slate',
} as const
const icons = {
  current: WalletCards,
  savings: PiggyBank,
  fixed_term: CalendarClock,
  card: CreditCard,
  loan: HandCoins,
  cash: Banknote,
  depot: ChartLine,
  other: Landmark,
}
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { money, signedMoney } = useFormat()
useHead({ title: () => t('netWorth.title') })

// The choice lives in the address. Net worth compares nothing, so that part of it stays out.
const running = today().slice(0, 7)
const choice = computed(() => parseChoice(route.query, running, !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  const { compare: _, ...query } = choiceQuery({ ...choice.value, ...part })
  void router.replace({ query: { ...query, range: route.query.range } })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const range = computed({
  get: () => (route.query.range === 'all' || route.query.range === 'six' ? route.query.range : 'year'),
  set: (range: string) => void router.replace({ query: { ...route.query, range } }),
})
const netWorth = useNetWorthQuery(choice, () => range.value === 'all')
const history = computed(
  () =>
    shown.value?.months.filter(
      (m) => range.value !== 'six' || m.month >= addMonths(choice.value.month, -5),
    ) ?? [],
)
const { groups, accounts, preferences } = useAccountOrder()
const currencies = computed(() => netWorth.data.value?.currencies ?? [])
// Without a known balance there is no figure, not even zero. These accounts stand apart.
const missing = computed(() => netWorth.data.value?.missing_currencies ?? [])
const shown = computed(
  () => currencies.value.find((item) => item.currency === choice.value.currency) ?? currencies.value[0],
)
const currency = computed({
  get: () => shown.value?.currency ?? '',
  set: (value: string) => change({ currency: value }),
})
const kinds = computed(() => {
  const parts = shown.value?.composition ?? []
  const accounts = shown.value?.accounts ?? []
  const sizes = barLengths(parts.map((k) => k.amount?.replace('-', '') ?? '0'))
  const sum = sizes.reduce((a, b) => a + b, 0)
  let start = 0
  return parts.map((k, i) => {
    const changes = accounts.filter((a) => a.kind === k.kind).flatMap((a) => (a.change ? [a.change] : []))
    const width = sum ? (sizes[i]! * 100) / sum : 0
    const x = start
    start += width
    return {
      ...k,
      width,
      x,
      tone: kindTones[k.kind],
      change: changes.length === k.count ? reportSum(...changes) : null,
    }
  })
})
const figures = computed(() => {
  const month = shown.value?.months.find((item) => item.month === choice.value.month)
  if (!month) return []
  return [
    { name: t('netWorth.figure.total'), value: month.amount },
    { name: t('netWorth.figure.assets'), value: month.assets },
    { name: t('netWorth.figure.debts'), value: month.debts },
    ...(month.change ? [{ name: t('reports.thisMonth'), value: month.change }] : []),
    ...(month.year_change ? [{ name: t('reports.annual'), value: month.year_change }] : []),
  ]
})
const statisticsStatus = useViewState(netWorth, () => currencies.value.length + missing.value.length)

const error = computed(() => netWorth.error.value ?? accounts.error.value ?? preferences.error.value)
const status = computed(() => {
  if (accounts.error.value || preferences.error.value) return 'error'
  if (!accounts.data.value || !preferences.data.value) return 'loading'
  return statisticsStatus.value
})
function retry() {
  return Promise.all([netWorth.refetch(), accounts.refetch(), preferences.refetch()])
}

const viewOptions = computed(() => [
  { value: 'person', label: t('statistics.filter.person') },
  { value: 'household', label: t('statistics.filter.household') },
])
const currencyOptions = computed(() =>
  currencies.value.map((item) => ({ value: item.currency, label: item.currency })),
)
</script>

<template>
  <ViewFrame
    report-actions
    :title="t('netWorth.title')"
    :description="t('reports.worthIntro')"
    :status="status"
    :error="error"
    :empty-title="t('netWorth.empty.title')"
    :empty-text="t('netWorth.empty.text')"
    @retry="retry"
  >
    <template #actions>
      <div role="group" :aria-label="t('netWorth.filter')" class="flex flex-wrap items-center gap-3">
        <ReportSwitch
          v-if="session.me?.household"
          v-model="view"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
        <MonthPicker :month="choice.month" :running="running" @change="change({ month: $event })" />
        <SelectField
          v-if="currencyOptions.length > 1"
          v-model="currency"
          class="w-28 [&_label]:sr-only"
          :label="t('statistics.filter.currency')"
          :options="currencyOptions"
        />
      </div>
    </template>
    <template #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/accounts')">{{ t('netWorth.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <template v-if="shown">
      <ul
        v-if="shown.accounts_missing || shown.accounts_stale"
        class="flex flex-col gap-1 text-sm text-muted-foreground"
      >
        <li v-if="shown.accounts_missing">{{ t('netWorth.missing', shown.accounts_missing) }}</li>
        <li v-if="shown.accounts_stale">{{ t('netWorth.stale', shown.accounts_stale) }}</li>
      </ul>
      <div class="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <StatisticsBalances
          :key="currency"
          :balances="history"
          :view="choice.view"
          :range="range"
          :currency="currency"
          :title="t('netWorth.course.title')"
          :chart-label="t('netWorth.course.chart')"
          :series-name="t('netWorth.figure.total')"
        >
          <template #summary>
            <div class="flex flex-wrap justify-between gap-3 pr-20">
              <dl v-if="figures[0]" class="flex flex-wrap gap-x-3 text-sm text-muted-foreground">
                <div class="w-full">
                  <dt>{{ figures[0].name }}</dt>
                  <dd class="text-3xl font-semibold text-foreground min-[901px]:text-4xl">
                    {{ money(figures[0].value, currency) }}
                  </dd>
                </div>
                <div
                  v-for="item in figures.slice(3)"
                  :key="item.name"
                  class="flex flex-row-reverse gap-1"
                  :class="
                    !item.value.startsWith('-') && !sameAmount(item.value, '0') && 'text-(color:--payment-in)'
                  "
                >
                  <dt>{{ item.name }}</dt>
                  <dd>{{ signedMoney(item.value, currency) }}</dd>
                </div>
              </dl>
              <p v-else>{{ t('netWorth.noMonth') }}</p>
              <ReportSwitch
                v-model="range"
                class="self-start"
                :label="t('reports.period')"
                :options="['six', 'year', 'all'].map((value) => ({ value, label: t(`reports.${value}`) }))"
              />
            </div> </template
        ></StatisticsBalances>
        <section class="min-w-0 rounded-xl border bg-card p-5">
          <h2 class="font-semibold">{{ t('reports.kinds') }}</h2>
          <svg aria-hidden="true" class="my-4 h-3 w-full rounded">
            <rect
              v-for="k in kinds"
              :key="k.kind"
              :x="k.x + '%'"
              :width="k.width + '%'"
              height="100%"
              :fill="'var(--mark-' + k.tone + ')'"
            />
          </svg>
          <dl class="divide-y">
            <div v-for="k in kinds" :key="k.kind" class="flex items-center justify-between gap-2 py-3">
              <dt class="flex items-center gap-3 font-semibold">
                <ReportMark :tone="k.tone"><component :is="icons[k.kind]" class="size-4" /></ReportMark
                ><span
                  >{{ t(`accountKind.${k.kind}`)
                  }}<span class="block text-sm font-normal text-muted-foreground">{{
                    t('reports.accounts', k.count)
                  }}</span></span
                >
              </dt>
              <dd class="text-right font-semibold">
                {{ k.amount ? money(k.amount, currency) : t('netWorth.noBalance')
                }}<span v-if="k.change" class="block text-sm font-normal text-muted-foreground">{{
                  signedMoney(k.change, currency)
                }}</span>
              </dd>
            </div>
          </dl>
          <details v-if="figures[0]" class="border-t py-3">
            <summary class="cursor-pointer list-none font-semibold">
              <span class="float-right">{{ money(figures[0].value, currency) }}</span>{{ figures[0].name }}
            </summary>
            <p v-for="item in figures.slice(1, 3)" :key="item.name">
              {{ item.name }} · {{ money(item.value, currency) }}
            </p>
          </details>
        </section>
      </div>
      <NetWorthAccounts :groups="groups" :accounts="shown.accounts" :currency="currency" />
    </template>
    <NetWorthAccounts
      v-for="item in missing"
      :key="item.currency"
      :groups="groups"
      :accounts="item.accounts"
      :currency="item.currency"
      :title="t('netWorth.unknown', { currency: item.currency })"
      :text="t('netWorth.unknownText')"
    />
  </ViewFrame>
</template>
