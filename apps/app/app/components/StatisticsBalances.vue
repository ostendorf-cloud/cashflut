<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Info, Table2, ChartLine } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'
import { VisArea, VisAxis, VisLine, VisScatter, VisXYContainer } from '@unovis/vue'
import {
  ChartContainer,
  ChartCrosshair,
  ChartTooltip,
  ChartTooltipContent,
  componentToString,
  type ChartConfig,
} from '#ui/components/ui/chart'

// The balances at the end of each month as a line. What is computed back from the transactions is a
// dashed line of its own. Balances open no list: they come from the bank. The net worth draws its
// course with it too, under its own names. The compact chart of the overview shows only the course:
// the net worth page says which part is computed back.
const props = defineProps<{
  compact?: boolean
  view?: StatisticsView
  range?: string
  balances: Schemas['StatisticsBalance'][]
  currency: string
  title?: string
  chartLabel?: string
  seriesName?: string
}>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money, monthName, tick } = useFormat()
const { periodName } = usePeriodNames()
const heading = useId()
const title = computed(() => props.title ?? t('statistics.balances.title'))
const chartLabel = computed(() => props.chartLabel ?? t('statistics.balances.chart'))
const seriesName = computed(() => props.seriesName ?? t('statistics.balances.balance'))

const config = computed<ChartConfig>(() => ({
  balance: { label: seriesName.value, color: 'var(--chart-1)' },
}))

interface Point {
  index: number
  month: string
  amount: number | undefined
  stored: number | undefined
  computed: number | undefined
  text: { period: string; balance: string } | null
}

// One point per month from the first balance on. A month without one leaves a gap.
const points = computed<Point[]>(() => {
  const first = props.balances[0]?.month
  const last = props.balances.at(-1)?.month
  if (!first || !last) return []
  const months: string[] = []
  for (let month = first; month <= last; month = addMonths(month, 1)) months.push(month)
  const byMonth = new Map(props.balances.map((item) => [item.month, item]))
  const found = months.map((month) => byMonth.get(month))
  return months.map((month, index) => {
    const item = found[index]
    // A line needs a number for the height of a point.
    const amount = item ? Number(item.amount) : undefined
    // The dashed line reaches the stored point beside a computed one.
    const dashed = item?.computed || found[index - 1]?.computed || found[index + 1]?.computed
    return {
      index,
      month,
      amount,
      stored: item?.computed ? undefined : amount,
      computed: dashed ? amount : undefined,
      text: item ? { period: periodName(item), balance: money(item.amount, props.currency) } : null,
    }
  })
})

const endpoint = (point: Point) =>
  point.index === points.value.length - 1 ? (point.text?.balance ?? '') : ''
// The compact chart marks only the last balance. Its area starts a little below the lowest balance,
// and its height is counted from there.
const endDot = (point: Point) => (point.index === points.value.length - 1 ? 8 : 0)
const floor = computed(() => {
  const amounts = points.value.flatMap((point) => point.amount ?? [])
  const low = Math.min(...amounts)
  return low - (Math.max(...amounts) - low) * 0.35
})
const above = (point: Point) => (point.amount === undefined ? undefined : point.amount - floor.value)
const x = (point: Point) => point.index
const all = (point: Point) => point.amount
const stored = (point: Point) => point.stored
const computedPart = (point: Point) => point.computed
const monthTick = (index: number | Date) => {
  const point = points.value[Number(index)]
  return point ? monthName(point.month, 'short') : ''
}
const valueTick = (value: number | Date) => tick(Number(value))

// The period stays in the text of a point although no series shows it: the tooltip is cached by its text.
const render = componentToString(config.value, ChartTooltipContent, {
  labelFormatter: (at: number | Date) => points.value[Number(at)]?.text?.period ?? '',
})
const tooltip = (point: Point, at: number | Date) => (point.text ? (render?.(point.text, at) ?? '') : '')

const hasComputed = computed(() => props.balances.some((item) => item.computed))
const hasStale = computed(() => props.balances.some((item) => item.accounts_stale))
const hasMissing = computed(() => props.balances.some((item) => item.accounts_missing > 0))
const tableOpen = ref(false)
</script>

<template>
  <section
    class="relative flex min-w-0 flex-col gap-3"
    :class="!compact && 'rounded-xl border bg-card p-4'"
    :aria-labelledby="heading"
  >
    <slot name="summary" />
    <h2 :id="heading" :class="(compact || $slots.summary) && 'sr-only'" class="pr-20 font-semibold">
      {{ title }}
    </h2>
    <p v-if="balances.length === 0" class="text-sm text-muted-foreground">
      {{ t('statistics.balances.empty') }}
    </p>
    <template v-else>
      <ul v-if="hasComputed && !compact" class="flex flex-wrap gap-4 text-sm">
        <li class="flex items-center gap-1.5">
          <svg class="h-2 w-6" aria-hidden="true">
            <line x1="0" y1="4" x2="24" y2="4" stroke="var(--chart-1)" stroke-width="2" />
          </svg>
          {{ t('statistics.balances.stored') }}
        </li>
        <li class="flex items-center gap-1.5">
          <svg class="h-2 w-6" aria-hidden="true">
            <line
              x1="0"
              y1="4"
              x2="24"
              y2="4"
              stroke="var(--chart-1)"
              stroke-width="2"
              stroke-dasharray="4 4"
            />
          </svg>
          {{ t('statistics.balances.computed') }}
        </li>
      </ul>
      <ChartContainer
        v-if="!tableOpen"
        :config="config"
        class="aspect-auto"
        :class="compact ? 'mt-3 h-36' : range ? 'min-h-48 flex-1' : 'h-50'"
        role="img"
        :aria-label="chartLabel"
      >
        <VisXYContainer :data="points" :duration="0">
          <VisArea
            v-if="compact"
            :x="x"
            :y="above"
            :baseline="floor"
            color="var(--chart-1)"
            :opacity="0.1"
            curve-type="linear"
          />
          <VisLine
            :x="x"
            :y="compact ? all : stored"
            color="var(--chart-1)"
            :line-width="2"
            curve-type="linear"
          />
          <VisLine
            v-if="!compact"
            :x="x"
            :y="computedPart"
            color="var(--chart-1)"
            :line-width="2"
            curve-type="linear"
            :line-dash-array="[4, 4]"
          />
          <VisScatter
            :label="compact ? undefined : endpoint"
            label-position="right"
            label-color="var(--foreground)"
            :label-hide-overlapping="false"
            :x="x"
            :y="all"
            color="var(--chart-1)"
            :size="compact ? endDot : 8"
          />
          <VisAxis
            type="x"
            :tick-format="monthTick"
            :tick-values="compact ? [...new Set([0, points.length - 1])] : points.map(x)"
            :grid-line="false"
            :domain-line="!compact"
            :tick-line="!compact"
            :tick-text-hide-overlapping="true"
          />
          <VisAxis
            v-if="!compact"
            type="y"
            :tick-format="valueTick"
            :num-ticks="4"
            :domain-line="false"
            :tick-line="false"
          />
          <ChartTooltip />
          <ChartCrosshair :template="tooltip" color="transparent" />
        </VisXYContainer>
      </ChartContainer>

      <details
        v-if="!compact && (hasComputed || hasMissing || hasStale)"
        class="contents text-sm text-muted-foreground"
      >
        <summary
          class="flex absolute top-2 right-12 max-md:right-14 size-9 max-md:size-11 cursor-pointer items-center justify-center rounded-md hover:bg-muted"
        >
          <Info class="size-4" /><span class="sr-only">
            {{
              [
                hasComputed && t('statistics.balances.computed'),
                hasMissing && t('reports.coverage'),
                hasStale && t('reports.oldBalance'),
              ]
                .filter(Boolean)
                .join(' · ')
            }}
          </span>
        </summary>
        <p v-if="hasComputed" class="text-sm text-muted-foreground">{{ t('statistics.balances.note') }}</p>
        <p v-if="hasMissing" class="text-sm text-muted-foreground">
          {{ t('statistics.balances.missingNote') }}
        </p>
        <p v-if="hasStale">{{ t('reports.stale') }}</p>
      </details>
      <details
        v-if="!compact"
        class="order-last self-end"
        :class="tableOpen && 'w-full'"
        @toggle="tableOpen = ($event.target as HTMLDetailsElement).open"
      >
        <summary
          class="absolute top-2 right-2 flex size-9 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-muted max-md:size-11"
          :title="tableOpen ? t('reports.chart') : t('statistics.data')"
        >
          <component :is="tableOpen ? ChartLine : Table2" class="size-4" /><span class="sr-only">
            {{ tableOpen ? t('reports.chart') : t('statistics.data') }}</span
          >
        </summary>
        <div class="overflow-x-auto" tabindex="0" role="group" :aria-label="title">
          <table class="w-full text-sm">
            <thead>
              <tr class="border-b">
                <th scope="col" class="p-2 text-left font-medium">{{ t('reports.period') }}</th>
                <th scope="col" class="p-2 text-right font-medium">{{ seriesName }}</th>
                <th scope="col" class="p-2 text-left font-medium">{{ t('statistics.balances.details') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="item in balances" :key="item.month" class="border-b">
                <th scope="row" class="p-2 text-left font-normal whitespace-nowrap">
                  <NuxtLink
                    v-if="view"
                    class="underline"
                    :to="
                      localePath({ path: '/net-worth', query: { month: item.month, currency, view, range } })
                    "
                    >{{ periodName(item) }}</NuxtLink
                  >
                  <span v-else>{{ periodName(item) }}</span>
                </th>
                <td class="p-2 text-right whitespace-nowrap tabular-nums">
                  {{ money(item.amount, currency) }}
                </td>
                <td class="p-2 text-muted-foreground">
                  <span v-if="item.computed" class="block">{{ t('statistics.balances.computed') }}</span>
                  <span v-if="item.accounts_missing > 0" class="block">
                    {{ t('statistics.balances.missing', item.accounts_missing) }}
                  </span>
                  <span v-if="item.accounts_stale" class="block">
                    {{ t('statistics.balances.stale', item.accounts_stale) }}
                  </span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </details>
    </template>
  </section>
</template>
