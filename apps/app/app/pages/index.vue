<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t, locale } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => t('nav.overview') })
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const accounts = useAccountsQuery()
// Without a month the address means the running period, which the server knows.
const report = computed(() => {
  const { view, month } = parseChoice(route.query, '', !!session.household)
  const account_id = parseFilters(route.query).account_id || undefined
  return { view, month, account_id }
})
const accountOptions = computed(() => [
  { value: '', label: t('transactions.filter.allAccounts') },
  ...(accounts.data.value?.items ?? [])
    .filter((a) => report.value.view === 'person' || a.space.kind === 'household')
    .map((a) => ({ value: a.id, label: a.name })),
])
function change(part: Partial<typeof report.value>) {
  const { view, month, account_id } = { ...report.value, ...part }
  void router.replace({ query: { view, month: month || undefined, account_id } })
}
const overview = useOverviewQuery(report)
const period = usePeriod(
  () => report.value.month,
  () => overview.data.value?.period,
)
const status = useViewState(overview, () => (overview.data.value ? 1 : 0))
const filtered = computed(() =>
  accountOptions.value.find((a) => a.value && a.value === report.value.account_id),
)
</script>
<template>
  <ViewFrame
    compact-header
    :title="t('nav.overview')"
    :description="
      new Intl.DateTimeFormat(locale, {
        weekday: 'long',
        month: 'long',
        day: 'numeric',
        timeZone: 'UTC',
      }).format(new Date())
    "
    :status="status"
    :error="overview.error.value"
    :empty-title="t('overview.empty')"
    :empty-text="t('overview.choose')"
    @retry="overview.refetch()"
  >
    <template #banner><ConsentBanner v-if="!overview.data.value" overview /></template>
    <template #actions>
      <MonthPicker
        :month="period.shown.value"
        :running="period.running.value"
        :text="period.span.value"
        @change="change({ month: period.address($event) })"
      />
      <ReportSwitch
        v-if="session.household"
        :model-value="report.view"
        :label="t('statistics.filter.view')"
        :options="[
          { value: 'person', label: t('statistics.filter.person') },
          { value: 'household', label: t('statistics.filter.household') },
        ]"
        @update:model-value="change({ view: $event as StatisticsView, account_id: undefined })"
      />
    </template>
    <template v-if="overview.data.value?.period">
      <ExcludedBookings :count="overview.data.value.excluded_bookings" />
      <p v-if="filtered" class="text-sm text-muted-foreground">
        {{ t('overview.filtered', { account: filtered.label }) }}
      </p>
      <OverviewCards :report="report" :data="overview.data.value" :period="overview.data.value.period">
        <template #options>
          <PeriodPanel
            :data="overview.data.value"
            :accounts="accountOptions"
            :account="report.account_id ?? ''"
            @account="change({ account_id: $event || undefined })"
          />
        </template>
      </OverviewCards>
      <div v-if="!overview.data.value.defaults.length">
        <h2>{{ t('overview.empty') }}</h2>
        <p>{{ t('overview.choose') }}</p>
        <div class="flex flex-wrap gap-3">
          <UiButton as-child
            ><NuxtLink :to="localePath('/connections')">{{ t('accounts.empty.action') }}</NuxtLink></UiButton
          >
          <UiButton variant="outline" as-child
            ><NuxtLink :to="localePath('/accounts')">{{ t('nav.accounts') }}</NuxtLink></UiButton
          >
        </div>
      </div>
    </template>
  </ViewFrame>
</template>
