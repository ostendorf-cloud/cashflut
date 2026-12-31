<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  Banknote,
  ShoppingCart,
  PiggyBank,
  ArrowLeftRight,
  CalendarPlus,
  FileText,
  Wallet,
} from '@lucide/vue'
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
const { money, monthName, day } = useFormat()
useHead({ title: () => t('forecast.title') })

// The view and the currency live in the address. A forecast has no month and compares nothing.
const choice = computed(() => parseChoice(route.query, today().slice(0, 7), !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  const { view, currency } = { ...choice.value, ...part }
  void router.replace({ query: currency ? { view, currency } : { view } })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const forecast = useForecastQuery(view)
const currencies = computed(() => forecast.data.value?.currencies ?? [])
const shown = computed(
  () => currencies.value.find((item) => item.currency === choice.value.currency) ?? currencies.value[0],
)
const currency = computed({
  get: () => shown.value?.currency ?? '',
  set: (value: string) => change({ currency: value }),
})
const status = useViewState(forecast, () => currencies.value.length)

const amount = (value: string | null) =>
  value === null ? t('forecast.unknown') : money(value, currency.value)
const last = computed(() => shown.value?.months.at(-1))
const goalSpace = computed(() =>
  view.value === 'household' ? session.household?.id : session.me?.personal_space_id,
)
const highlights = computed(
  () =>
    shown.value?.schedule?.filter((p) => p.infrequent).sort((a, b) => a.due_on.localeCompare(b.due_on)) ?? [],
)
const based = computed(() => {
  const usual = shown.value?.usual
  if (!usual) return []
  return [
    { icon: Banknote, tone: 'green' as const, name: t('forecast.based.income'), value: usual.income },
    { icon: ShoppingCart, tone: 'amber' as const, name: t('forecast.based.spending'), value: usual.spending },
    { icon: PiggyBank, tone: 'blue' as const, name: t('forecast.based.saved'), value: usual.saved },
    { icon: ArrowLeftRight, tone: 'violet' as const, name: t('forecast.based.moved'), value: usual.moved },
    {
      icon: CalendarPlus,
      tone: 'green' as const,
      name: t('forecast.receipts'),
      value: shown.value?.receipts_per_month ?? '0.00',
    },
    { icon: FileText, tone: 'indigo' as const, name: t('forecast.based.contracts'), value: usual.contracts },
    ...(usual.costs
      ? [{ icon: Wallet, tone: 'slate' as const, name: t('reports.costs'), value: usual.costs }]
      : []),
  ]
})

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
    :title="t('forecast.title')"
    :description="t('forecast.description')"
    :status="status"
    :error="forecast.error.value"
    :empty-title="t('forecast.empty.title')"
    :empty-text="t('forecast.empty.text')"
    @retry="forecast.refetch()"
  >
    <template #actions>
      <div role="group" :aria-label="t('forecast.filter')" class="flex flex-wrap items-end gap-3">
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          class="w-40"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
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
        <NuxtLink :to="localePath('/accounts')">{{ t('forecast.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <template v-if="shown">
      <dl
        class="grid grid-cols-2 rounded-xl border bg-card sm:grid-cols-3"
        :class="{ 'lg:grid-cols-4': shown.interest !== null }"
      >
        <div class="flex min-w-0 flex-col gap-1 p-4">
          <dt class="text-sm text-muted-foreground">{{ t('forecast.figure.balance') }}</dt>
          <dd class="text-lg font-semibold break-words tabular-nums">{{ amount(shown.balance) }}</dd>
        </div>
        <template v-if="last">
          <div class="flex min-w-0 flex-col gap-1 p-4">
            <dt class="text-sm text-muted-foreground">
              {{ t('forecast.figure.end', { month: monthName(last.month) }) }}
            </dt>
            <dd class="text-lg font-semibold break-words tabular-nums">{{ amount(last.amount) }}</dd>
            <dd class="text-sm break-words text-muted-foreground">
              {{ t('forecast.between', { low: amount(last.low), high: amount(last.high) }) }}
            </dd>
          </div>
          <div class="flex min-w-0 flex-col gap-1 p-4">
            <dt class="text-sm text-muted-foreground">{{ t('forecast.figure.left') }}</dt>
            <dd class="text-lg font-semibold break-words tabular-nums">
              {{ amount(shown.left_per_month) }}
            </dd>
          </div>
          <div v-if="shown.interest !== null" class="flex min-w-0 flex-col gap-1 p-4">
            <dt class="text-sm text-muted-foreground">{{ t('forecast.figure.interest') }}</dt>
            <dd class="text-lg font-semibold break-words tabular-nums">
              {{ amount(shown.interest) }}
            </dd>
            <dd class="text-sm break-words text-muted-foreground">
              {{
                shown.after_tax
                  ? t('interestTax.after', { tax: amount(shown.estimated_tax) })
                  : t('interest.beforeTax')
              }}
            </dd>
          </div>
        </template>
      </dl>
      <p v-if="shown.accounts_missing > 0" class="text-sm text-muted-foreground">
        {{ t('forecast.missing', shown.accounts_missing) }}
      </p>

      <p v-if="shown.balance !== null">{{ t('forecast.coverage', { count: shown.full_months }) }}</p>
      <NuxtLink
        v-if="shown.suggest_income"
        class="underline"
        :to="localePath({ path: '/contracts', query: { view, currency, suggestions: 'income' } })"
        >{{ t('forecast.review') }}</NuxtLink
      >
      <template v-if="shown.months.length > 0 && shown.balance !== null">
        <div class="grid min-w-0 items-start gap-5 xl:grid-cols-[3fr_2fr]">
          <ForecastCourse
            :key="currency"
            :balance="shown.balance"
            :months="shown.months"
            :payments="shown.schedule"
            :currency="currency"
            :has-interest="shown.interest !== null"
          />
          <section class="flex min-w-0 flex-col gap-3" aria-labelledby="forecast-based">
            <h2 id="forecast-based" class="font-semibold">{{ t('forecast.based.title') }}</h2>
            <p class="text-sm text-muted-foreground">
              {{ t('forecast.based.text', shown.full_months) }} {{ t('forecast.residual') }}
            </p>
            <dl class="divide-y rounded-lg border bg-card">
              <div v-for="item in based" :key="item.name" class="flex flex-wrap justify-between gap-x-4 p-3">
                <dt class="flex items-center gap-2">
                  <CustomMark :color-key="item.name" :tone="item.tone"
                    ><component :is="item.icon" class="size-4" /></CustomMark
                  >{{ item.name }}
                </dt>
                <dd
                  class="ml-auto self-center tabular-nums"
                  :class="item.tone === 'green' && 'text-(color:--payment-in)'"
                >
                  {{ amount(item.value) }}
                </dd>
              </div>
            </dl>
            <details class="text-sm text-muted-foreground">
              <summary class="min-h-6 cursor-pointer max-md:min-h-11">{{ t('reports.calculation') }}</summary>
              {{ t('reports.explanation') }}
            </details>
            <NuxtLink class="underline" :to="localePath({ path: '/goals', query: { space: goalSpace } })">{{
              t('goals.title')
            }}</NuxtLink>
          </section>
        </div>
        <section v-if="highlights.length" aria-labelledby="highlights" class="grid gap-3">
          <h2 id="highlights" class="font-semibold">{{ t('reports.highlights') }}</h2>
          <ul class="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
            <li v-for="(p, i) in highlights" :key="i" class="grid gap-1 rounded-xl border bg-card p-4">
              <strong class="flex items-center gap-2 wrap-anywhere"
                ><CustomMark :color-key="p.name" :initials="p.name.slice(0, 1)" />{{ p.name }}</strong
              >{{ day(p.due_on)
              }}<SignedAmount :amount="p.amount" :currency="currency" :expense="!p.income" />
            </li>
          </ul>
        </section>
      </template>
      <p v-else class="rounded-lg border border-dashed p-4">
        {{ shown.balance === null ? t('forecast.noBalance') : t('forecast.tooShort') }}
      </p>
    </template>
  </ViewFrame>
</template>
