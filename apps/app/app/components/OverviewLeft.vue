<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import OpenPayments from './OpenPayments.vue'

// What is left of a period in one currency: the figure, its parts as a bar and the lines that add
// up to it. What is booked opens its list, what is still to come its payments.
const props = defineProps<{
  group: Schemas['OverviewMonth']
  data: Schemas['MoneyOverview']
  period: Schemas['ReportPeriod']
  running: boolean
  link: (currency: string, figure: Figure) => string
  view: StatisticsView
}>()
const { t } = useI18n()
const { count, money, signedMoney, dayMonth } = useFormat()

const negative = (amount: string) => (/[1-9]/.test(amount) ? opposite(amount) : amount)
const saving = computed(() => props.group.saving_total ?? props.group.saved)
const left = computed(() => props.group.left)
const payments = computed(() => {
  const lines = (props.data.open ?? []).filter((line) => line.currency === props.group.currency)
  const costs = lines.filter((line) => line.kind === 'payment')
  return {
    costs,
    saving: lines.filter((line) => line.kind === 'saving'),
    income: lines.filter((line) => line.kind === 'income' || line.kind === 'estimate'),
  }
})
const note = computed(() => {
  if (!left.value) return t('overview.noRate')
  if (!props.running) return ''
  if (props.period.fallback) return t('overview.noSalary')
  if (props.period.late) return t('overview.lateSalary')
  const days = props.period.days_left
  if (!days) return ''
  return props.group.per_day
    ? t(
        'overview.perDay',
        { amount: money(props.group.per_day, props.group.currency), days: count(days) },
        days,
      )
    : t('overview.daysLeft', { days: count(days) }, days)
})

// The part still to come has the color of what is spent, hatched, so the two stay apart without color.
const spentColor = 'var(--category-amber-fill)'
const parts = computed(() => {
  if (!left.value) return []
  const lengths = monthlyParts(props.group.spending, props.group.costs_open ?? '0', saving.value, left.value)
  const fills = [
    spentColor,
    `repeating-linear-gradient(135deg, ${spentColor} 0 4px, color-mix(in srgb, ${spentColor} 50%, var(--card)) 4px 8px)`,
    'var(--category-blue-fill)',
    'var(--category-green-fill)',
  ]
  return lengths.map((length, i) => ({ length, fill: fills[i] })).filter((part) => part.length > 0)
})
const tone = computed(() => {
  if (!left.value) return ''
  return isNegative(left.value) ? 'text-(color:--payment-out)' : 'text-(color:--payment-in)'
})
</script>

<template>
  <div>
    <p
      class="my-1 text-4xl leading-tight font-semibold tabular-nums wrap-anywhere max-md:text-3xl"
      :class="tone"
    >
      {{ left ? money(left, group.currency) : t('overview.unavailable', { currency: group.currency }) }}
    </p>
    <p v-if="note" class="text-sm text-muted-foreground">{{ note }}</p>
    <div v-if="parts.length" aria-hidden="true" class="mt-4.5 mb-3 flex h-3.5 gap-0.5">
      <div
        v-for="(part, i) in parts"
        :key="i"
        class="min-w-0 rounded-sm"
        :style="{ width: part.length + '%', background: part.fill }"
      />
    </div>
    <div class="mt-3.5 divide-y text-sm tabular-nums">
      <div>
        <NuxtLink
          class="flex items-center justify-between gap-3 py-2 hover:underline max-md:min-h-11"
          :to="link(group.currency, 'income')"
          ><span
            >{{ period.kind === 'salary' ? t('overview.line.salary') : t('overview.line.income') }}
            <span class="text-muted-foreground">{{
              t('overview.line.since', { date: dayMonth(period.from) })
            }}</span></span
          ><span class="whitespace-nowrap">{{ money(group.income, group.currency) }}</span></NuxtLink
        >
      </div>
      <div v-if="group.income_open != null">
        <component
          :is="payments.income.length ? OpenPayments : 'div'"
          :title="t('overview.line.incomeOpen')"
          :lines="payments.income"
          :view="view"
          :class="!payments.income.length && 'flex items-center justify-between gap-3 py-2'"
        >
          <span
            >{{ t('overview.line.incomeOpen') }}
            <span class="text-muted-foreground">{{ count(group.income_open_count ?? 0) }}</span></span
          ><span class="whitespace-nowrap">{{ signedMoney(group.income_open, group.currency) }}</span>
        </component>
      </div>
      <div>
        <NuxtLink
          class="flex items-center justify-between gap-3 py-2 hover:underline max-md:min-h-11"
          :to="link(group.currency, 'spending')"
          ><span>{{ t('overview.line.spent') }}</span
          ><span class="whitespace-nowrap">{{
            signedMoney(negative(group.spending), group.currency)
          }}</span></NuxtLink
        >
      </div>
      <div v-if="group.costs_open != null">
        <component
          :is="payments.costs.length ? OpenPayments : 'div'"
          :title="t('overview.line.costsOpen')"
          :lines="payments.costs"
          :view="view"
          :class="!payments.costs.length && 'flex items-center justify-between gap-3 py-2'"
        >
          <span
            >{{ t('overview.line.costsOpen') }}
            <span class="text-muted-foreground">{{ count(group.costs_open_count ?? 0) }}</span></span
          ><span class="whitespace-nowrap">{{
            signedMoney(negative(group.costs_open), group.currency)
          }}</span>
        </component>
      </div>
      <div :class="left && 'border-b-muted-foreground!'">
        <OpenPayments
          v-if="payments.saving.length"
          :title="t('overview.line.saving')"
          :lines="payments.saving"
          :view="view"
        >
          <span>{{ t('overview.line.saving') }}</span><span class="whitespace-nowrap">{{
            signedMoney(negative(saving), group.currency)
          }}</span>
          <template #booked>
            <NuxtLink
              class="flex items-center justify-between gap-3 border-b py-3 hover:underline"
              :to="link(group.currency, 'saved')"
              ><span>{{ t('overview.line.savedBooked') }}</span
              ><span class="tabular-nums">{{ money(group.saved, group.currency) }}</span></NuxtLink
            >
          </template>
        </OpenPayments>
        <NuxtLink
          v-else
          class="flex items-center justify-between gap-3 py-2 hover:underline max-md:min-h-11"
          :to="link(group.currency, 'saved')"
          ><span>{{ t('overview.line.saving') }}</span
          ><span class="whitespace-nowrap">{{
            signedMoney(negative(saving), group.currency)
          }}</span></NuxtLink
        >
      </div>
      <div v-if="left" class="flex items-center justify-between gap-3 py-2 font-semibold">
        <span>{{ t('overview.line.left') }}</span><span class="whitespace-nowrap" :class="tone">{{
          money(left, group.currency)
        }}</span>
      </div>
    </div>
  </div>
</template>
