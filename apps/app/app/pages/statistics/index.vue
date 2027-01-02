<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('statistics.title') })

// The choice lives in the address, so a reload and the way back from a list show the same figures.
// Without a month it means the running period, which the server knows.
const choice = computed(() => parseChoice(route.query, '', !!session.me?.household))
function change(part: Partial<StatisticsChoice>) {
  void router.replace({ query: choiceQuery({ ...choice.value, ...part }) })
}
const view = computed({
  get: () => choice.value.view,
  set: (value: string) => change({ view: value as StatisticsView }),
})

const statistics = useStatisticsQuery(choice)
const period = usePeriod(
  () => choice.value.month,
  () => statistics.data.value?.period,
)
const currencies = computed(() => statistics.data.value?.currencies ?? [])
const shown = computed(() => currencies.value[0])
const currency = computed(() => shown.value?.currency ?? 'EUR')
// The lists behind the figures need the currency that is shown.
const linked = computed(() => ({
  ...choice.value,
  month: period.shown.value,
  currency: currency.value,
}))
const figures = computed(() => shown.value?.months.find((item) => item.month === period.shown.value))
const status = useViewState(statistics, () => currencies.value.length)

const viewOptions = computed(() => [
  { value: 'person', label: t('statistics.filter.person') },
  { value: 'household', label: t('statistics.filter.household') },
])
</script>

<template>
  <ViewFrame
    report-actions
    :title="t('statistics.title')"
    :description="
      period.shown.value !== period.running.value
        ? period.name.value
        : statistics.data.value?.period?.kind === 'salary'
          ? t('statistics.runningPeriod')
          : t('statistics.running')
    "
    :status="status"
    :error="statistics.error.value"
    :empty-title="t('statistics.empty.title')"
    :empty-text="t('statistics.empty.text')"
    @retry="statistics.refetch()"
  >
    <template #actions>
      <div role="group" :aria-label="t('statistics.filter.label')" class="flex flex-wrap items-center gap-3">
        <ReportSwitch
          v-if="session.me?.household"
          v-model="view"
          :label="t('statistics.filter.view')"
          :options="viewOptions"
        />
        <MonthPicker
          :month="period.shown.value"
          :running="period.running.value"
          :text="period.span.value"
          @change="change({ month: period.address($event) })"
        />
      </div>
    </template>
    <template #empty-action>
      <UiButton as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/connections')">{{ t('statistics.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <ExcludedBookings :count="statistics.data.value?.excluded_bookings" />
    <template v-if="shown">
      <StatisticsFigures
        v-if="figures"
        :figures="figures"
        :previous="shown.months.find((m) => m.month === addMonths(period.shown.value, -1))"
        :currency="currency"
        :choice="linked"
      />
      <div class="grid min-w-0 gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <StatisticsMonths
          v-if="shown.months.length > 0"
          :key="currency"
          :months="shown.months"
          :currency="currency"
          :choice="linked"
        />
        <StatisticsCategories
          :categories="shown.categories"
          :currency="currency"
          :average-months="shown.average_months"
          :periods="shown.months"
          :choice="linked"
          @compare="change({ compare: $event as Comparison })"
        />
        <StatisticsBalances
          :key="currency"
          :view="choice.view"
          :balances="shown.balances"
          :currency="currency"
        />
        <div class="grid min-w-0 gap-4">
          <StatisticsCounterparties
            :recipients="shown.recipients"
            :counterparties="shown.counterparties"
            :periods="shown.months"
            :currency="currency"
            :choice="linked"
          />
        </div>
      </div>
    </template>
  </ViewFrame>
</template>
