<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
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
const figures = computed(() => {
  const month = shown.value?.months.find((item) => item.month === choice.value.month)
  if (!month) return []
  return [
    { name: t('netWorth.figure.total'), value: month.amount },
    { name: t('netWorth.figure.assets'), value: month.assets },
    { name: t('netWorth.figure.debts'), value: month.debts },
    ...(month.change ? [{ name: t('reports.change'), value: month.change }] : []),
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
    :title="t('netWorth.title')"
    :status="status"
    :error="error"
    :empty-title="t('netWorth.empty.title')"
    :empty-text="t('netWorth.empty.text')"
    @retry="retry"
  >
    <template #actions>
      <div role="group" :aria-label="t('netWorth.filter')" class="flex flex-wrap items-end gap-3">
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          class="w-40"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
        <MonthPicker :month="choice.month" :running="running" @change="change({ month: $event })" />
        <SelectField
          v-if="currencyOptions.length > 1"
          v-model="currency"
          class="w-28"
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
      <p v-if="choice.month === running" class="text-sm text-muted-foreground">
        {{ t('statistics.running') }}
      </p>
      <dl
        v-if="figures.length > 0"
        class="grid grid-cols-2 rounded-xl border bg-card sm:grid-cols-3 xl:grid-cols-5"
      >
        <div v-for="item in figures" :key="item.name" class="flex min-w-0 flex-col gap-1 p-4">
          <dt class="text-sm text-muted-foreground">{{ item.name }}</dt>
          <dd class="text-lg font-semibold break-words tabular-nums">
            {{
              item.name === t('reports.change') || item.name === t('reports.annual')
                ? signedMoney(item.value, currency)
                : money(item.value, currency)
            }}
          </dd>
        </div>
      </dl>
      <p v-else class="text-sm text-muted-foreground">{{ t('netWorth.noMonth') }}</p>
      <ul
        v-if="shown.accounts_missing || shown.accounts_stale"
        class="flex flex-col gap-1 text-sm text-muted-foreground"
      >
        <li v-if="shown.accounts_missing">{{ t('netWorth.missing', shown.accounts_missing) }}</li>
        <li v-if="shown.accounts_stale">{{ t('netWorth.stale', shown.accounts_stale) }}</li>
      </ul>
      <div class="grid min-w-0 items-start gap-5 xl:grid-cols-[3fr_2fr]">
        <div class="grid min-w-0 gap-3">
          <SelectField
            v-model="range"
            class="max-w-48"
            :label="t('reports.period')"
            :options="['six', 'year', 'all'].map((value) => ({ value, label: t(`reports.${value}`) }))"
          />
          <StatisticsBalances
            :key="currency"
            :balances="history"
            :view="choice.view"
            :range="range"
            :currency="currency"
            :title="t('netWorth.course.title')"
            :chart-label="t('netWorth.course.chart')"
            :series-name="t('netWorth.figure.total')"
          />
        </div>
        <section v-if="shown.composition?.length" class="rounded-xl border bg-card p-5">
          <h2 class="font-semibold">{{ t('reports.kinds') }}</h2>
          <dl class="divide-y">
            <div
              v-for="k in shown.composition"
              :key="k.kind"
              class="flex flex-wrap items-center justify-between gap-2 py-4"
            >
              <dt class="flex items-center gap-2">
                <CustomMark :color-key="k.kind" :initials="t(`accountKind.${k.kind}`).slice(0, 1)" />{{
                  t(`accountKind.${k.kind}`)
                }}
                ({{ k.count }})
              </dt>
              <dd class="font-semibold">
                {{ k.amount ? money(k.amount, currency) : t('netWorth.noBalance') }}
              </dd>
            </div>
          </dl>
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
