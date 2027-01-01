<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { SlidersHorizontal } from '@lucide/vue'

const { t, locale } = useI18n()
const localePath = useLocalePath()
const { money, day, monthName } = useFormat()
useHead({ title: () => t('nav.overview') })
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const accounts = useAccountsQuery()
const running = new Date().toISOString().slice(0, 7)
const report = computed(() => {
  const { view, month } = parseChoice(route.query, running, !!session.household)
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
  void router.replace({ query: { ...report.value, ...part } })
}
const overview = useOverviewQuery(report)
const options = ref(false)
const currencies = computed(() => overview.data.value?.currencies ?? [])
const status = useViewState(overview, () => (overview.data.value ? 1 : 0))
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
      <div
        v-if="session.household"
        role="group"
        :aria-label="t('statistics.filter.view')"
        class="flex rounded-lg border"
      >
        <UiButton
          v-for="view in ['person', 'household'] as const"
          :key="view"
          size="sm"
          class="max-md:h-11 max-md:px-1.5"
          :variant="report.view === view ? 'secondary' : 'ghost'"
          :aria-pressed="report.view === view"
          @click="change({ view, account_id: undefined })"
          >{{ t(`statistics.filter.${view}`) }}</UiButton
        >
      </div>
      <CustomDetailPanel :title="t('overview.report')" :close-label="t('dialog.close')">
        <template #trigger
          ><UiButton
            variant="outline"
            size="icon"
            class="max-md:size-11"
            :aria-label="
              t('overview.report') +
              ' · ' +
              monthName(report.month) +
              ' · ' +
              (accountOptions.find((a) => a.value === (report.account_id ?? ''))?.label ??
                t('transactions.filter.account'))
            "
            ><SlidersHorizontal aria-hidden="true" /></UiButton
        ></template>
        <MonthPicker :month="report.month" :running="running" @change="change({ month: $event })" />
        <SelectField
          :model-value="report.account_id ?? ''"
          :options="accountOptions"
          :label="t('transactions.filter.account')"
          @update:model-value="change({ account_id: $event || undefined })"
        /> </CustomDetailPanel
    ></template>
    <template #dialogs
      ><OverviewOptions
        v-if="options && overview.data.value"
        v-model:open="options"
        :data="overview.data.value"
    /></template>
    <template v-if="overview.data.value">
      <ExcludedBookings :count="overview.data.value.excluded_bookings" />
      <OverviewCards :report="report" :data="overview.data.value" />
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
    <section v-if="overview.data.value" class="space-y-4">
      <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
        <h2 class="text-xl font-semibold">{{ t('overview.available') }}</h2>
        <UiButton v-if="overview.data.value.defaults.length" variant="outline" @click="options = true">{{
          t('overview.options')
        }}</UiButton>
      </div>
      <p v-if="!currencies.length">{{ t('overview.noneSelected') }}</p>
      <p v-else>{{ t('overview.through', { date: day(overview.data.value.cutoff) }) }}</p>
      <p v-if="currencies.length && overview.data.value.fallback">{{ t('overview.fallback') }}</p>
      <div v-for="group in currencies" :key="group.currency" class="rounded-lg border bg-card p-4 space-y-3">
        <p class="text-3xl font-semibold tabular-nums wrap-anywhere">
          {{
            group.remaining
              ? money(group.remaining, group.currency)
              : t('overview.unavailable', { currency: group.currency })
          }}
        </p>
        <OverviewWarning
          v-for="line in group.lines.filter(
            (item) => !item.missing_rate && !item.amount && item.kind !== 'expired',
          )"
          :key="line.account_id"
          :line="line"
        />
        <p v-if="group.lines.some((item) => item.missing_rate)" class="text-sm text-muted-foreground">
          {{ t('rates.incomplete') }}
        </p>
        <details v-if="group.lines.some((item) => item.amount || item.original_amount)">
          <summary class="cursor-pointer py-3 font-medium">{{ t('overview.breakdown') }}</summary>
          <ul class="divide-y">
            <li
              v-for="(line, index) in group.lines.filter((item) => item.amount || item.original_amount)"
              :key="index"
              :data-layout-record="[line.kind, line.account_id, line.name, line.due].join(' ')"
              class="flex flex-wrap justify-between gap-2 py-3"
            >
              <div class="min-w-0 wrap-anywhere">
                <NuxtLink
                  class="underline"
                  :to="
                    localePath(
                      line.kind === 'balance'
                        ? `/accounts/${line.account_id}`
                        : { path: '/contracts', query: { account_id: line.account_id } },
                    )
                  "
                  >{{ line.name }}</NuxtLink
                >
                <p class="text-sm text-muted-foreground">
                  {{ t(`overview.kind.${line.kind}`) }} {{ line.due && day(line.due) }}
                  <strong v-if="line.late">{{ t('people.late') }}</strong>
                </p>
              </div>
              <span class="tabular-nums"
                ><span v-if="line.amount">{{ money(line.amount, group.currency) }}</span>
                <span
                  v-if="line.original_amount && line.original_currency"
                  :class="line.amount && 'block text-xs text-muted-foreground'"
                  >{{ money(line.original_amount, line.original_currency) }}</span
                ></span
              >
            </li>
          </ul>
        </details>
      </div>
    </section>
  </ViewFrame>
</template>
