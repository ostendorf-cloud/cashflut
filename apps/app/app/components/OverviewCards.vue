<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
defineProps<{ upcoming: Schemas['OverviewLine'][] }>()
const { t } = useI18n()
const { day, money } = useFormat()
const localePath = useLocalePath()
const month = today().slice(0, 7)
const statistics = useStatisticsQuery({ month, view: 'person' })
const recurring = useRecurringQuery()
const budgets = useBudgetsQuery()
const connections = useConnectionsQuery()
const booked = computed(() =>
  (statistics.data.value?.currencies ?? []).flatMap((c) =>
    c.months
      .filter((m) => m.month === month)
      .map((m) => ({
        ...m,
        currency: c.currency,
        unsorted: c.categories.some((item) => !item.category_ids.length && /[1-9]/.test(item.spent)),
      })),
  ),
)
const tight = computed(() => budgets.data.value?.items.some((b) => b.state === 'over' || b.state === 'tight'))
const expired = computed(() =>
  connections.data.value?.items.some((c) => c.state === 'expired' || c.state === 'revoked'),
)
const fixed = computed(() => recurring.data.value?.totals.filter((c) => /[1-9]/.test(c.fixed)))
</script>
<template>
  <div class="grid gap-3 sm:grid-cols-2 @6xl/page-frame:grid-cols-3 @7xl/page-frame:grid-cols-4">
    <NuxtLink v-if="upcoming.length" :to="localePath('/contracts')" class="rounded-lg border p-4">
      <h2 class="font-semibold">{{ t('overview.upcoming') }}</h2>
      <p v-for="(line, index) in upcoming.slice(0, 4)" :key="index" class="mt-2 wrap-anywhere">
        {{ line.due && day(line.due) }} · {{ line.name }} ·
        {{ line.amount && money(line.amount, line.currency) }}
        <span v-if="line.kind === 'estimate'">{{ t('overview.kind.estimate') }}</span>
      </p>
    </NuxtLink>
    <NuxtLink v-if="fixed?.length" :to="localePath('/contracts')" class="rounded-lg border p-4"
      ><h2 class="font-semibold">{{ t('contracts.sums.fixedPerMonth') }}</h2>
      <p v-for="c in fixed" :key="c.currency">{{ money(c.fixed, c.currency) }}</p></NuxtLink
    >
    <template v-for="c in booked" :key="c.currency">
      <section v-if="/[1-9]/.test(c.spending + c.income) || c.unsorted" class="rounded-lg border p-4">
        <h2 class="font-semibold">{{ t('overview.booked') }}</h2>
        <NuxtLink
          v-for="figure in ['income', 'spending'] as const"
          :key="figure"
          class="block py-2 underline"
          :to="
            localePath({
              path: '/statistics/transactions',
              query: { month, currency: c.currency, figure, view: 'person' },
            })
          "
          >{{ t(`overview.${figure}`) }} · {{ money(c[figure], c.currency) }}</NuxtLink
        >
        <NuxtLink
          v-if="c.unsorted"
          class="block py-2 underline"
          :to="
            localePath({
              path: '/statistics/transactions',
              query: { month, currency: c.currency, figure: 'spending', unsorted: 'true' },
            })
          "
          >{{ t('recurring.unsorted') }}</NuxtLink
        >
      </section>
    </template>
    <NuxtLink v-if="tight" class="rounded-lg border p-4 underline" :to="localePath('/budgets')">{{
      t('overview.tight')
    }}</NuxtLink>
    <NuxtLink v-if="expired" class="rounded-lg border p-4 underline" :to="localePath('/bank-access')">{{
      t('overview.expired')
    }}</NuxtLink>
  </div>
</template>
