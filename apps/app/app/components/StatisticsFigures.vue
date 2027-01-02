<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The figures of the chosen period. Each one opens its list, with the savings rate under the remainder.
const props = defineProps<{
  previous?: Schemas['StatisticsMonth']
  figures: Schemas['StatisticsMonth']
  currency: string
  choice: StatisticsChoice
}>()
const { t } = useI18n()
const { money, monthOnly, percent } = useFormat()
const { periodName } = usePeriodNames()
const { list } = useStatisticsLinks(() => props.choice)

function comparison(value: string, previous: string, before: Schemas['StatisticsMonth']) {
  const change = reportSum(value, opposite(previous))
  const amount = money(withoutSign(change), props.currency)
  const less = change.startsWith('-')
  // Two periods with a salary have no month of their own that a comparison could name.
  if (!isCalendarMonth(props.figures) || !isCalendarMonth(before)) {
    if (sameAmount(change, '0')) return t('reports.samePeriod')
    return t(less ? 'reports.lessThanPeriod' : 'reports.moreThanPeriod', { amount })
  }
  if (sameAmount(change, '0')) return t('reports.sameMonth')
  return t(less ? 'reports.lessThan' : 'reports.moreThan', { amount, month: monthOnly(before.month) })
}
const items = computed(() => {
  const month = props.figures.month
  const item = (figure: 'income' | 'saved' | 'spending' | 'remaining', value: string, text: string) => ({
    name: t(`statistics.figure.${figure}`),
    text,
    to: sameAmount(value, '0') ? null : list(figureFilter(figure, month)),
    note:
      figure === 'remaining'
        ? t('statistics.figure.savingsRate') +
          ' ' +
          (props.figures.savings_rate === null ? t('statistics.noRate') : percent(props.figures.savings_rate))
        : props.previous
          ? comparison(value, props.previous[figure], props.previous)
          : t('statistics.categories.noValue'),
  })
  const amount = (figure: 'income' | 'saved' | 'spending' | 'remaining', value: string) =>
    item(figure, value, money(value, props.currency))

  return [
    amount('income', props.figures.income),
    amount('spending', props.figures.spending),
    amount('saved', props.figures.saved),
    amount('remaining', props.figures.remaining),
  ]
})
</script>

<template>
  <dl class="grid grid-cols-2 rounded-xl border bg-card @4xl/page-frame:grid-cols-4">
    <div v-for="item in items" :key="item.name" class="relative flex min-w-0 flex-col gap-1 p-4">
      <dt class="text-sm text-muted-foreground">{{ item.name }}</dt>
      <dd
        :class="item.name === t('statistics.figure.income') && 'text-(color:--payment-in)'"
        class="text-xl font-semibold break-words"
      >
        <StatisticsAmount
          v-if="item.to"
          class="after:absolute after:inset-0"
          :to="item.to"
          :label="t('statistics.open', { name: item.name, month: periodName(figures), amount: item.text })"
        >
          {{ item.text }}
        </StatisticsAmount>
        <span v-else class="inline-flex min-h-6 items-center max-md:min-h-11">{{ item.text }}</span>
      </dd>
      <dd class="text-sm text-muted-foreground">{{ item.note }}</dd>
    </div>
  </dl>
</template>
