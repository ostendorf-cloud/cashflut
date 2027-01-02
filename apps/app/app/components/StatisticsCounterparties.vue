<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Store, ArrowDownLeft } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'

// The counterparties with the most spending in the chosen month.
const props = defineProps<{
  recipients?: Schemas['StatisticsRecipient'][]
  counterparties: Schemas['StatisticsCounterparty'][]
  currency: string
  choice: StatisticsChoice
  periods: PeriodDays[]
}>()
const { mark } = useCategories()
const localePath = useLocalePath()
const { t } = useI18n()
const { money } = useFormat()
const names = usePeriodNames(() => props.periods)
const { list } = useStatisticsLinks(() => props.choice)

// The page of a recipient reads calendar months, and a salary period touches two of them.
const months = computed(() =>
  calendarMonths(
    props.periods.find((item) => item.month === props.choice.month) ?? { month: props.choice.month },
  ),
)
const recipient = (row: Schemas['StatisticsRecipient']) => ({
  path: localePath('/recipients/' + row.transaction_id),
  query: { view: props.choice.view, ...months.value, side: row.side, currency: props.currency },
})

const rows = computed(() => {
  const lengths = barLengths(props.counterparties.map((item) => item.spent))
  return props.counterparties.map((item, index) => {
    const text = money(item.spent, props.currency)
    return {
      name: item.name,
      text,
      length: lengths[index]!,
      to: sameAmount(item.spent, '0')
        ? null
        : list(figureFilter('spending', props.choice.month, { counterparty: item.name })),
      label: t('statistics.open', { name: item.name, month: names.name(props.choice.month), amount: text }),
    }
  })
})
</script>

<template>
  <section class="min-w-0 rounded-xl border bg-card p-4">
    <h2 class="font-semibold">{{ t('statistics.counterparties.title') }}</h2>
    <ul class="divide-y">
      <li
        v-for="r in recipients?.filter((row) => row.side === 'spending').slice(0, 3)"
        :key="r.transaction_id"
      >
        <NuxtLink class="flex items-center gap-3 py-3 hover:bg-muted" :to="recipient(r)">
          <CategoryMark v-if="mark(r.category_id)" :mark="mark(r.category_id)" /><ReportMark
            v-else
            tone="slate"
            ><Store class="size-4" /></ReportMark
          ><span class="min-w-0 grow font-semibold wrap-anywhere"
            >{{ r.name
            }}<span v-if="r.count" class="block text-sm font-normal text-muted-foreground">{{
              t('reports.payments', r.count)
            }}</span></span
          ><strong class="shrink-0 whitespace-nowrap">{{
            money(r.total.replace(/^-/, ''), currency)
          }}</strong>
        </NuxtLink>
      </li>
    </ul>
    <details>
      <summary class="cursor-pointer py-2 text-sm text-muted-foreground">{{ t('reports.more') }}</summary>
      <section v-if="recipients?.length" class="grid min-w-0 gap-3">
        <h2 class="font-semibold">{{ t('recipient.title') }}</h2>
        <template v-for="side in ['income', 'spending'] as const" :key="side">
          <template v-if="recipients.filter((r) => r.side === side).length > (side === 'spending' ? 3 : 0)">
            <h3 class="font-medium">{{ t(`statistics.figure.${side}`) }}</h3>
            <ul class="divide-y rounded-lg border">
              <li
                v-for="r in recipients.filter((row) => row.side === side).slice(side === 'spending' ? 3 : 0)"
                :key="r.transaction_id"
              >
                <NuxtLink class="flex flex-wrap justify-between gap-2 p-4" :to="recipient(r)">
                  <span class="min-w-0 flex items-center gap-2 wrap-anywhere"
                    ><CategoryMark v-if="mark(r.category_id)" :mark="mark(r.category_id)" /><ReportMark
                      v-else
                      tone="slate"
                      ><ArrowDownLeft class="size-4"
                    /></ReportMark>
                    {{ r.name }}</span
                  ><span v-if="r.count" class="grow text-sm text-muted-foreground">{{
                    t('reports.payments', r.count)
                  }}</span>
                  <SignedAmount :amount="r.total" :currency="currency" />
                </NuxtLink>
              </li>
            </ul>
          </template>
        </template>
      </section>
      <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
        {{ t('statistics.counterparties.empty') }}
      </p>
      <ul
        v-else
        class="divide-y rounded-lg border bg-card"
        :aria-label="t('statistics.counterparties.title')"
      >
        <li v-for="item in rows" :key="item.name" class="flex flex-col gap-2 p-4 relative">
          <div class="flex flex-wrap items-baseline justify-between gap-x-4">
            <p class="flex gap-2 items-center min-w-0 font-medium break-words">
              <ReportMark tone="slate"><Store class="size-4" /></ReportMark> {{ item.name }}
            </p>
            <p class="font-semibold">
              <StatisticsAmount class="after:absolute after:inset-0" :to="item.to" :label="item.label">{{
                item.text
              }}</StatisticsAmount>
            </p>
          </div>
          <StatisticsBar :length="item.length" />
        </li>
      </ul>
      <p class="text-sm text-muted-foreground">{{ t('statistics.counterparties.note') }}</p>
    </details>
  </section>
</template>
