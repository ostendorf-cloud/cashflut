<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Table2, ChartBar } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'

// The spending per category with the chosen comparison. An entry can hold the category of both
// spaces. Unsorted is one entry without a category.
const props = defineProps<{
  categories: Schemas['StatisticsCategory'][]
  currency: string
  averageMonths: number
  /** The chosen period and those before it, for their names. */
  periods: PeriodDays[]
  choice: StatisticsChoice
}>()
const emit = defineEmits<{ compare: [value: string] }>()
const { t } = useI18n()
const { money, percent } = useFormat()
const names = usePeriodNames(() => props.periods)
const months = computed(() => props.periods.every(isCalendarMonth))
const { list } = useStatisticsLinks(() => props.choice)
const { name, mark } = useStatisticsCategoryName(() => props.choice.view)

const options = computed(() => [
  {
    value: 'previous',
    label: t(months.value ? 'statistics.categories.previous' : 'statistics.categories.previousPeriod'),
  },
  { value: 'last_year', label: t('statistics.categories.lastYear') },
  { value: 'average', label: t('statistics.categories.average') },
])
const compare = computed({ get: () => props.choice.compare, set: (value) => emit('compare', value) })

const span = computed(() => comparedMonths(props.choice.month, props.choice.compare, props.averageMonths))
const spanName = computed(() => (span.value ? names.span(span.value.from, span.value.to) : ''))

const fields = { previous: 'previous_month', last_year: 'same_month_last_year', average: 'average' } as const

function row(item: Schemas['StatisticsSubcategory']) {
  const title = name(item.category_ids)
  const part = { category_id: item.category_ids, unsorted: item.category_ids.length === 0 }
  const link = (from: string, to: string, when: string, amount: string) => ({
    to: sameAmount(amount, '0') ? null : list(figureFilter('spending', from, { ...part, to })),
    text: money(amount, props.currency),
    label: t('statistics.open', { name: title, month: when, amount: money(amount, props.currency) }),
  })
  const month = props.choice.month
  const before = item[fields[props.choice.compare]]
  return {
    key: item.category_ids.join() || 'unsorted',
    name: title,
    mark: mark(item.category_ids),
    change: before === null || !span.value ? null : spendingChange(item.spent, before),
    spent: link(month, month, names.name(month), item.spent),
    before:
      before === null || !span.value ? null : link(span.value.from, span.value.to, spanName.value, before),
  }
}

const rows = computed(() => {
  const lengths = barLengths(props.categories.map((item) => item.spent))
  return props.categories.map((item, index) => ({
    ...row(item),
    length: lengths[index]!,
    subcategories: item.subcategories.map(row),
  }))
})

const tableOpen = ref(false)
function description(change: string | null) {
  if (change === null) return t('statistics.categories.noValue')
  if (change === '0')
    return compare.value === 'previous'
      ? t(months.value ? 'reports.sameMonth' : 'reports.samePeriod')
      : compare.value === 'average'
        ? t('reports.sameAverage')
        : t('reports.sameYear')
  return t(change.startsWith('-') ? 'reports.decrease' : 'reports.increase', {
    amount: percent(withoutSign(change)),
  })
}
const expanded = ref(false)
</script>

<template>
  <section
    class="flex min-w-0 flex-col gap-2 rounded-xl border bg-card p-4"
    aria-labelledby="statistics-categories"
  >
    <div class="flex items-start gap-1">
      <div class="flex min-h-9 min-w-0 grow flex-wrap items-center justify-between gap-x-1 gap-y-2">
        <h2 id="statistics-categories" class="font-semibold max-md:text-sm">
          <span class="max-md:sr-only">{{ t('statistics.categories.title') }}</span><span
            class="md:hidden"
            aria-hidden="true"
            >{{ t('categories.title') }}</span
          >
        </h2>
        <SelectField
          v-model="compare"
          class="ml-auto w-fit! max-w-full [&_label]:sr-only [&_select]:w-fit! [&_select]:max-w-full [&_select]:border-0! [&_select]:bg-transparent! [&_select]:shadow-none! [&_select]:pr-7! [&_select]:pl-0! [&_select]:text-xs!"
          :label="t('statistics.filter.compare')"
          :options="options"
        />
      </div>
      <UiButton
        v-if="rows.length"
        variant="ghost"
        size="icon"
        class="shrink-0 text-muted-foreground"
        :aria-label="tableOpen ? t('reports.chart') : t('statistics.data')"
        @click="tableOpen = !tableOpen"
        ><ChartBar v-if="tableOpen" /><Table2 v-else
      /></UiButton>
    </div>
    <p v-if="choice.compare === 'average'" class="text-xs text-muted-foreground">
      {{ t('statistics.categories.averageOver', averageMonths) }}
    </p>
    <p v-if="rows.length === 0" class="text-xs text-muted-foreground">
      {{ t('statistics.categories.empty') }}
    </p>
    <div
      v-else-if="tableOpen"
      class="overflow-x-auto"
      tabindex="0"
      role="group"
      :aria-label="t('statistics.categories.title')"
    >
      <table class="w-full text-sm">
        <thead>
          <tr>
            <th class="text-left">{{ t('statistics.categories.title') }}</th>
            <th class="text-right">{{ names.name(choice.month) }}</th>
            <th class="text-right">{{ spanName }}</th>
          </tr>
        </thead>
        <tbody v-for="group in rows" :key="group.key">
          <tr v-for="item in [group, ...group.subcategories]" :key="item.key" class="border-t">
            <th class="text-left" :class="item !== group && 'pl-3 font-normal'">{{ item.name }}</th>
            <td v-for="(entry, index) in [item.spent, item.before]" :key="index" class="py-2 text-right">
              <StatisticsAmount :to="entry?.to ?? null" :label="entry?.label">{{
                entry?.text ?? t('statistics.categories.noValue')
              }}</StatisticsAmount>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <ul v-else class="divide-y" :aria-label="t('statistics.categories.title')">
      <li
        v-for="item in expanded ? rows : rows.slice(0, 5)"
        :key="item.key"
        class="relative flex flex-col gap-1 py-3 pl-12"
      >
        <div class="flex flex-wrap items-baseline justify-between gap-x-4">
          <p class="min-w-0 font-medium break-words">
            <CategoryMark class="absolute left-0 top-4" :mark="item.mark" />{{ item.name }}
          </p>
          <p class="font-semibold">
            <StatisticsAmount
              class="max-md:min-h-6! after:absolute after:inset-0"
              :to="item.spent.to"
              :label="item.spent.label"
              >{{ item.spent.text }}</StatisticsAmount
            >
          </p>
        </div>
        <StatisticsBar :color="item.mark?.color" :length="item.length" />
        <p class="text-xs text-muted-foreground">
          <StatisticsAmount
            class="relative max-md:min-h-6!"
            :title="item.before?.label"
            :to="item.before?.to ?? null"
            :label="item.before?.label"
            >{{ description(item.change) }}</StatisticsAmount
          >
        </p>
        <details v-if="item.subcategories.length" class="relative">
          <summary class="min-h-6 cursor-pointer max-md:min-h-11 text-sm">
            {{ t('statistics.categories.subcategoriesOf', { name: item.name }) }}
          </summary>
          <ul
            class="flex flex-col gap-2 border-l pl-3"
            :aria-label="t('statistics.categories.subcategoriesOf', { name: item.name })"
          >
            <li v-for="sub in item.subcategories" :key="sub.key" class="flex flex-col">
              <div class="flex flex-wrap items-baseline justify-between gap-x-4 text-sm">
                <p class="flex items-center gap-2 min-w-0 break-words">
                  <CategoryMark :mark="sub.mark" />{{ sub.name }}
                </p>
                <p>
                  <StatisticsAmount :to="sub.spent.to" :label="sub.spent.label">{{
                    sub.spent.text
                  }}</StatisticsAmount>
                </p>
              </div>
              <p class="text-xs text-muted-foreground">
                <StatisticsAmount
                  class="relative max-md:min-h-6!"
                  :title="sub.before?.label"
                  :to="sub.before?.to ?? null"
                  :label="sub.before?.label"
                  >{{ description(sub.change) }}</StatisticsAmount
                >
              </p>
            </li>
          </ul>
        </details>
      </li>
    </ul>
    <UiButton
      v-if="!tableOpen && rows.length > 5"
      variant="ghost"
      class="ml-12 self-start px-0!"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
      >{{ expanded ? t('reports.less') : t('reports.extra', rows.length - 5) }}</UiButton
    >
  </section>
</template>
