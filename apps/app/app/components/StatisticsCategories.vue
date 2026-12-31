<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The spending per category with the chosen comparison. An entry can hold the category of both
// spaces. Unsorted is one entry without a category.
const props = defineProps<{
  categories: Schemas['StatisticsCategory'][]
  currency: string
  averageMonths: number
  choice: StatisticsChoice
}>()
const emit = defineEmits<{ compare: [value: string] }>()
const { t } = useI18n()
const { money, monthName, percent } = useFormat()
const { list } = useStatisticsLinks(() => props.choice)
const { name, mark } = useStatisticsCategoryName(() => props.choice.view)

const options = computed(() => [
  { value: 'previous', label: t('statistics.categories.previous') },
  { value: 'last_year', label: t('statistics.categories.lastYear') },
  { value: 'average', label: t('statistics.categories.average') },
])
const compare = computed({ get: () => props.choice.compare, set: (value) => emit('compare', value) })

const span = computed(() => comparedMonths(props.choice.month, props.choice.compare, props.averageMonths))
const spanName = computed(() => {
  if (!span.value) return ''
  const { from, to } = span.value
  return from === to ? monthName(from) : t('statistics.span', { from: monthName(from), to: monthName(to) })
})

const fields = { previous: 'previous_month', last_year: 'same_month_last_year', average: 'average' } as const

function row(item: Schemas['StatisticsSubcategory']) {
  const title = name(item.category_ids)
  const part = { category_id: item.category_ids, unsorted: item.category_ids.length === 0 }
  const link = (from: string, to: string, when: string, amount: string) => ({
    to: list(figureFilter('spending', from, { ...part, to })),
    zero: sameAmount(amount, '0'),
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
    spent: link(month, month, monthName(month), item.spent),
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

const compareLabel = computed(() => options.value.find((item) => item.value === compare.value)!.label)
const expanded = ref(false)
</script>

<template>
  <section
    class="flex min-w-0 flex-col gap-2 rounded-xl border bg-card p-4"
    aria-labelledby="statistics-categories"
  >
    <div class="flex items-center justify-between gap-2">
      <h2 id="statistics-categories" class="font-semibold">{{ t('statistics.categories.title') }}</h2>
      <SelectField
        v-model="compare"
        class="max-w-[46%] [&_label]:sr-only [&_select]:border-0 [&_select]:text-xs"
        :label="t('statistics.filter.compare')"
        :options="options"
      />
    </div>
    <p v-if="choice.compare === 'average'" class="text-xs text-muted-foreground">
      {{ t('statistics.categories.averageOver', averageMonths) }}
    </p>
    <p v-if="rows.length === 0" class="text-xs text-muted-foreground">
      {{ t('statistics.categories.empty') }}
    </p>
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
            <span v-if="item.spent.zero">{{ item.spent.text }}</span><StatisticsAmount
              v-else
              class="max-md:min-h-6! after:absolute after:inset-0"
              :to="item.spent.to"
              :label="item.spent.label"
              >{{ item.spent.text }}</StatisticsAmount
            >
          </p>
        </div>
        <StatisticsBar :color="item.mark?.color" :length="item.length" />
        <p class="text-xs text-muted-foreground">
          {{ compareLabel }}:
          <span v-if="item.change !== null">{{ percent(item.change) }} · </span>
          <span v-if="item.before?.zero">{{ item.before.text }}</span><StatisticsAmount
            v-else-if="item.before"
            class="relative max-md:min-h-6!"
            :to="item.before.to"
            :label="item.before.label"
          >
            {{ item.before.text }}
          </StatisticsAmount>
          <template v-else>{{ t('statistics.categories.noValue') }}</template>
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
                  <span v-if="sub.spent.zero">{{ sub.spent.text }}</span><StatisticsAmount
                    v-else
                    :to="sub.spent.to"
                    :label="sub.spent.label"
                    >{{ sub.spent.text }}</StatisticsAmount
                  >
                </p>
              </div>
              <p class="text-xs text-muted-foreground">
                {{ compareLabel }}:
                <span v-if="sub.change !== null">{{ percent(sub.change) }} · </span>
                <span v-if="sub.before?.zero">{{ sub.before.text }}</span><StatisticsAmount
                  v-else-if="sub.before"
                  :to="sub.before.to"
                  :label="sub.before.label"
                >
                  {{ sub.before.text }}
                </StatisticsAmount>
                <template v-else>{{ t('statistics.categories.noValue') }}</template>
              </p>
            </li>
          </ul>
        </details>
      </li>
    </ul>
    <UiButton
      v-if="rows.length > 5"
      variant="ghost"
      class="self-start"
      :aria-expanded="expanded"
      @click="expanded = !expanded"
      >{{ expanded ? t('reports.less') : t('reports.extra', rows.length - 5) }}</UiButton
    >
  </section>
</template>
