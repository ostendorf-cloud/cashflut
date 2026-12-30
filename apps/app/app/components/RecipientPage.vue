<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const props = defineProps<{ id: string }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { titleOf } = useTitle()
const { signedMoney, monthName, day } = useFormat()
const session = useSessionStore()
const route = useRoute()
const router = useRouter()
const detail = useTransactionDetail(props.id, false)
const booking = computed(() =>
  detail.data.value && 'booking_date' in detail.data.value ? detail.data.value : null,
)
const accounts = useAccountsQuery()
const filter = computed(() =>
  booking.value
    ? recipientFilter(
        route.query,
        booking.value.booking_date,
        booking.value.amount,
        booking.value.currency,
        !!session.me?.household,
      )
    : null,
)
const query = useRecipient(() => props.id, filter)
const report = computed(() => query.data.value?.pages[0])
const rows = computed(() => query.data.value?.pages.flatMap((p) => p.payments.items) ?? [])
const status = computed(() =>
  pickViewStatus(detail.status.value === 'error' ? 'error' : query.status.value, report.value ? 1 : 0),
)
const editing = ref(false)
const lengths = computed(() => barLengths(report.value?.months.map((m) => m.total.replace(/^-/, '')) ?? []))
const views = computed(() => [
  { value: 'person', label: t('statistics.filter.person') },
  { value: 'household', label: t('statistics.filter.household') },
])
const sides = computed(() =>
  ['income', 'spending', 'saved'].map((value) => ({ value, label: t(`statistics.figure.${value}`) })),
)
const currencies = computed(() => {
  const units = new Set([filter.value?.currency, booking.value?.currency])
  for (const account of accounts.data.value?.items ?? []) {
    units.add(account.currency)
    for (const balance of account.balances) units.add(balance.currency)
  }
  return [...units].flatMap((value) => (value && value !== 'XXX' ? [{ value, label: value }] : []))
})
function field(key: keyof RecipientFilter) {
  return computed({
    get: () => filter.value?.[key] ?? '',
    set: (value: string) => {
      if (!filter.value || !value) return
      const next = { ...filter.value, [key]: value }
      if (key === 'from' && next.from > next.to) next.to = next.from
      if (key === 'to' && next.to < next.from) next.from = next.to
      if (addMonths(next.from, 120) <= next.to) {
        if (key === 'from') next.to = addMonths(next.from, 119)
        else next.from = addMonths(next.to, -119)
      }
      void router.replace({ query: next })
    },
  })
}
const view = field('view'),
  side = field('side'),
  currency = field('currency'),
  from = field('from'),
  to = field('to')
useHead({ title: () => t('recipient.title') })
</script>
<template>
  <ViewFrame
    :title="report?.name || t('recipient.title')"
    :status="status"
    :error="detail.error.value ?? query.error.value"
    :empty-title="t('recipient.empty')"
    :empty-text="t('recipient.try')"
    @retry="detail.error.value ? detail.refetch() : query.refetch()"
  >
    <template #actions>
      <UiButton variant="outline" as-child
        ><NuxtLink :to="localePath('/statistics')">{{ t('statistics.title') }}</NuxtLink></UiButton
      >
      <UiButton v-if="booking" :aria-expanded="editing" @click="editing = !editing">{{
        t('recipient.edit')
      }}</UiButton>
    </template>
    <template #filters>
      <RecipientEditor
        v-if="editing && booking"
        :booking="booking"
        :group="report?.group_id"
        @close="editing = false"
      />
      <div v-if="filter" class="grid min-w-0 gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <TextField v-model="from" type="month" :label="t('transactions.filter.from')" />
        <TextField v-model="to" type="month" :label="t('transactions.filter.to')" />
        <SelectField
          v-if="session.me?.household"
          v-model="view"
          :label="t('statistics.filter.view')"
          :options="views"
        />
        <SelectField v-model="side" :label="t('recipient.side')" :options="sides" />
        <SelectField v-model="currency" :label="t('statistics.filter.currency')" :options="currencies" />
      </div>
    </template>
    <template v-if="report">
      <section class="grid gap-3">
        <h2 class="text-lg font-semibold">
          {{ t('recipient.total', { count: report.count, amount: signedMoney(report.total, currency) }) }}
        </h2>
        <p>
          {{
            report.average
              ? t('recipient.average', {
                  count: report.average_months,
                  amount: signedMoney(report.average, currency),
                })
              : t('recipient.noAverage')
          }}
        </p>
        <p class="text-sm text-muted-foreground">{{ t('recipient.full') }}</p>
        <ul class="grid gap-2" :aria-label="t('recipient.course')">
          <li v-for="(month, i) in report.months" :key="month.month" class="grid gap-1">
            <div class="flex flex-wrap justify-between gap-2">
              <span>{{ monthName(month.month) }} {{ month.eligible ? '' : t('recipient.excluded') }}</span
              ><SignedAmount :amount="month.total" :currency="currency" />
            </div>
            <StatisticsBar :length="lengths[i] ?? 0" />
          </li>
        </ul>
      </section>
      <h2 class="font-semibold">{{ t('recipient.counted') }}</h2>
      <p v-if="!rows.length">{{ t('recipient.empty') }} {{ t('recipient.try') }}</p>
      <ul v-else class="divide-y rounded-lg border">
        <li v-for="item in rows" :key="item.transaction.id">
          <NuxtLink
            :to="localePath('/transactions/' + item.transaction.id)"
            class="flex flex-wrap justify-between gap-2 p-4"
          >
            <span class="min-w-0 wrap-anywhere underline"
              >{{ titleOf(item.transaction) }} · {{ day(item.transaction.booking_date) }} ·
              {{ item.transaction.account_name }}</span
            >
            <SignedAmount
              :amount="item.counted_amount"
              :currency="currency"
              :transfer="item.transaction.own_transfer"
            />
          </NuxtLink>
        </li>
      </ul>
      <UiButton
        v-if="query.hasNextPage.value"
        variant="outline"
        :disabled="query.isLoading.value"
        @click="query.loadNextPage()"
        >{{ t('transactions.more') }}</UiButton
      >
    </template>
  </ViewFrame>
</template>
