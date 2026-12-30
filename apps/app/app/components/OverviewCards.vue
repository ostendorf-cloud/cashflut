<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Figure, StatisticsView } from '~/utils/statistics'
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{
  data: Schemas['MoneyOverview']
  report: { month: string; view: StatisticsView; account_id?: string }
}>()
const { t } = useI18n()
const { day, money, signedMoney, monthName } = useFormat()
const { titleOf } = useTitle()
const localePath = useLocalePath()

const categories = useStatisticsCategoryName(() => props.report.view)
const { mark, name } = useCategories()
const scope = computed(() => ({ view: props.report.view, account_id: props.report.account_id }))
const recurring = useRecurringQuery(scope)
const fixed = computed(() => recurring.data.value?.confirmed?.filter((item) => !sameAmount(item.fixed, '0')))
const budgets = useBudgetsQuery()
const warnings = computed(() =>
  budgets.data.value?.items.filter((item) => item.state === 'over' || item.state === 'tight'),
)
const net = useNetWorthQuery(() => ({ view: props.report.view, month: props.report.month }))
const worth = computed(() =>
  net.data.value?.currencies.map((c) => {
    const current = c.months.find((m) => m.month === props.report.month)
    const previous = c.months.find((m) => m.month === addMonths(props.report.month, -1))
    return {
      ...c,
      current,
      change: current && previous ? amountChange(current.amount, previous.amount) : null,
    }
  }),
)
function drill(currency: string, figure: Figure, ids?: string[]) {
  return localePath({
    path: '/statistics/transactions',
    query: {
      ...props.report,
      currency,
      figure,
      ...(ids?.length ? { category_id: ids } : ids ? { unsorted: 'true' } : {}),
    },
  })
}
const months = computed(() =>
  props.data.monthly?.map((item) => ({
    ...item,
    bars: barLengths(item.categories.map((c) => c.spent)),
    parts: monthlyParts(item.spending, item.saved, item.remainder),
  })),
)
</script>

<template>
  <div class="grid min-w-0 gap-4 @4xl/page-frame:grid-cols-2 @5xl/page-frame:grid-cols-3">
    <section class="min-w-0 space-y-2 rounded-xl border bg-card p-5 @4xl/page-frame:col-span-2">
      <h2 class="font-semibold">
        {{
          report.month === new Date().toISOString().slice(0, 7)
            ? t('overview.left')
            : t('overview.leftIn', { month: monthName(report.month) })
        }}
      </h2>
      <p v-if="!months?.length">{{ t('statistics.empty.title') }}</p>
      <div v-for="group in months" :key="group.currency" class="space-y-4">
        <NuxtLink
          :class="
            group.remainder.startsWith('-') ? 'text-(color:--payment-out)' : 'text-(color:--payment-in)'
          "
          class="block text-4xl font-semibold tabular-nums wrap-anywhere"
          :to="drill(group.currency, 'after_saving')"
          >{{ money(group.remainder, group.currency) }}</NuxtLink
        >
        <div
          v-if="group.parts.some(Boolean)"
          aria-hidden="true"
          class="flex h-3 overflow-hidden rounded-full"
        >
          <div
            v-for="(width, i) in group.parts"
            :key="i"
            :class="['bg-chart-2', 'bg-chart-3', 'bg-chart-1'][i]"
            :style="{ width: width + '%' }"
          />
        </div>
        <dl class="grid grid-cols-2 gap-3 @4xl/page-frame:grid-cols-4">
          <div
            v-for="figure in ['income', 'spending', 'saved', 'after_saving'] as const"
            :key="figure"
            class="min-w-0"
          >
            <dt class="text-sm text-muted-foreground">{{ t(`statistics.figure.${figure}`) }}</dt>
            <dd class="font-semibold tabular-nums wrap-anywhere">
              <NuxtLink :to="drill(group.currency, figure)" class="underline underline-offset-4">{{
                money(figure === 'after_saving' ? group.remainder : group[figure], group.currency)
              }}</NuxtLink>
            </dd>
          </div>
        </dl>
      </div>
      <h2 class="font-semibold">{{ t('overview.recent') }}</h2>
      <p v-if="!data.recent?.length">{{ t('statistics.empty.title') }}</p>
      <NuxtLink
        v-for="{ transaction: row, counted_amount } in data.recent"
        :key="row.id"
        :to="localePath('/transactions/' + row.id)"
        class="flex flex-wrap items-center gap-2 border-b py-2"
      >
        <CategoryMark :mark="mark(row.category_id)" /><span class="min-w-0 flex-1 break-words"
          >{{ titleOf(row)
          }}<small class="block text-muted-foreground"
            >{{ day(row.booking_date) }} · {{ row.account_name }}</small
          ></span
        ><SignedAmount :amount="counted_amount" :currency="row.currency" />
      </NuxtLink>
    </section>
    <section class="min-w-0 space-y-3 rounded-xl border bg-card p-4">
      <h2 class="font-semibold">{{ t('overview.attention') }}</h2>
      <ConsentBanner overview />
      <SortingLink />
      <UiSkeleton v-if="budgets.status.value === 'pending'" class="h-10" />
      <UiButton v-else-if="budgets.error.value" @click="budgets.refetch()"
        >{{ t('nav.budgets') }} · {{ t('states.error.retry') }}</UiButton
      >
      <NuxtLink
        v-for="budget in warnings"
        :key="budget.id"
        class="block break-words underline"
        :to="localePath('/budgets')"
        ><CategoryMark :mark="mark(budget.category_id)" /> {{ name(budget.category_id) }} ·
        {{ t(budgetStateKey(budget.state)) }}</NuxtLink
      >
    </section>

    <section class="min-w-0 rounded-xl border bg-card p-4">
      <h2 class="font-semibold">{{ t('statistics.categories.title') }}</h2>
      <div v-for="group in months" :key="group.currency">
        <NuxtLink
          v-for="category in group.categories.filter((c) => !sameAmount(c.spent, '0')).slice(0, 5)"
          :key="category.category_ids.join()"
          :to="drill(group.currency, 'spending', category.category_ids)"
          class="flex flex-wrap items-center gap-2 border-b py-2"
        >
          <CategoryMark :mark="categories.mark(category.category_ids)" /><span
            class="min-w-0 flex-1 break-words"
            >{{ categories.name(category.category_ids)
            }}<StatisticsBar :length="group.bars[group.categories.indexOf(category)] ?? 0" /></span
          >{{ money(category.spent, group.currency) }}
        </NuxtLink>
      </div>
      <p v-if="!months?.some((m) => m.categories.some((c) => !sameAmount(c.spent, '0')))">
        {{ t('statistics.categories.empty') }}
      </p>
    </section>
    <section class="min-w-0 rounded-xl border bg-card p-4">
      <h2 class="font-semibold">{{ t('overview.next') }}</h2>
      <p v-if="!data.next?.length">{{ t('overview.noNext') }}</p>
      <NuxtLink
        v-for="(line, index) in data.next"
        :key="index"
        class="flex flex-wrap justify-between gap-2 border-b py-3 wrap-anywhere"
        :to="
          localePath({
            path: '/contracts',
            query: { ...scope, account_id: line.account_id, payment: line.target_id },
          })
        "
        ><span
          >{{ line.name }}<small class="block">{{ line.due && day(line.due) }}</small></span
        ><SignedAmount v-if="line.amount" :amount="line.amount" :currency="line.currency"
      /></NuxtLink>
      <UiSkeleton v-if="recurring.status.value === 'pending'" class="h-10" />
      <UiButton v-else-if="recurring.error.value" @click="recurring.refetch()"
        >{{ t('contracts.sums.fixedPerMonth') }} · {{ t('states.error.retry') }}</UiButton
      >
      <NuxtLink
        v-for="c in fixed"
        :key="c.currency"
        class="block py-3 underline"
        :to="localePath({ path: '/contracts', query: scope })"
        >{{ t('contracts.sums.fixedPerMonth') }} · {{ money(c.fixed, c.currency) }}</NuxtLink
      >
    </section>
    <section class="min-w-0 space-y-2 rounded-xl border bg-card p-4">
      <h2 class="font-semibold">{{ t('netWorth.title') }}</h2>
      <UiSkeleton v-if="net.status.value === 'pending'" class="h-16" />
      <UiButton v-else-if="net.error.value" @click="net.refetch()">{{ t('states.error.retry') }}</UiButton>
      <p v-else-if="!worth?.length">{{ t('netWorth.empty.title') }}</p>
      <div v-for="c in worth" :key="c.currency" class="min-w-0">
        <NuxtLink
          :to="
            localePath({
              path: '/net-worth',
              query: { view: report.view, month: report.month, currency: c.currency },
            })
          "
          class="text-lg font-semibold underline"
          >{{ c.current ? money(c.current.amount, c.currency) : t('netWorth.noMonth') }}</NuxtLink
        >
        <span v-if="c.change" class="ml-2">{{
          t('overview.change', { amount: signedMoney(c.change, c.currency) })
        }}</span>
        <StatisticsBalances
          :balances="c.months"
          :currency="c.currency"
          :title="t('netWorth.course.title')"
          :chart-label="t('netWorth.course.chart')"
          :series-name="t('netWorth.figure.total')"
        />
      </div>
    </section>
  </div>
  <details v-if="data.upcoming.length">
    <summary class="cursor-pointer py-3">{{ t('overview.upcoming') }}</summary>
    <NuxtLink
      v-for="(line, index) in data.upcoming"
      :key="index"
      :to="
        localePath({
          path: '/contracts',
          query: { view: 'person', account_id: line.account_id, payment: line.target_id },
        })
      "
      class="block py-2 wrap-anywhere"
      >{{ line.due && day(line.due) }} · {{ line.name }} ·
      {{ line.amount && money(line.amount, line.currency) }}
      <span v-if="line.kind === 'estimate'">{{ t('overview.kind.estimate') }}</span></NuxtLink
    >
  </details>
</template>
