<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Figure, StatisticsView } from '~/utils/statistics'
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{
  data: Schemas['MoneyOverview']
  period: Schemas['ReportPeriod']
  report: { month: string; view: StatisticsView; account_id?: string }
}>()
const { t } = useI18n()
const { nearbyInWords, money, signedMoney, dayMonth } = useFormat()
const { periodName } = usePeriodNames()
const { titleOf } = useTitle()
const localePath = useLocalePath()

const banks = ref(0)
const sorting = ref(0)
const categories = useStatisticsCategoryName(() => props.report.view)
const { mark, name } = useCategories()
const budgets = useBudgetsQuery()
const warnings = computed(() =>
  budgets.data.value?.items.filter((item) => item.state === 'over' || item.state === 'tight'),
)
const running = computed(() => props.period.month === props.period.running_month)
const net = useNetWorthQuery(
  () => ({ view: props.report.view, month: props.report.month }),
  () => false,
  true,
)
const worth = computed(() =>
  net.data.value?.currencies.map((c) => {
    const current = c.months.find((m) => m.month === props.period.month)
    const previous = c.months.find((m) => m.month === addMonths(props.period.month, -1))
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
      view: props.report.view,
      ...(running.value ? {} : { month: props.period.month }),
      currency,
      ...figureQuery(
        figureFilter(figure, props.period.month, {
          reporting: 'EUR',
          period: 'own',
          category_id: ids ?? [],
          unsorted: ids?.length === 0,
          account_id: props.report.account_id,
        }),
      ),
    },
  })
}
const months = computed(() =>
  props.data.monthly?.map((item) => {
    const spent = item.categories.filter((c) => !sameAmount(c.spent, '0')).slice(0, 4)
    const bars = barLengths(spent.map((c) => c.spent))
    return { ...item, spent: spent.map((c, i) => ({ ...c, bar: bars[i]! })) }
  }),
)
const heading = computed(() => {
  if (!running.value) return t('overview.leftIn', { period: periodName(props.period) })
  return t(props.period.kind === 'salary' ? 'overview.left' : 'overview.leftMonth')
})
</script>

<template>
  <div class="grid min-w-0 gap-4">
    <div class="grid min-w-0 gap-4 @4xl/page-frame:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
      <section class="min-w-0 rounded-xl border bg-card p-4.5">
        <div class="flex items-start justify-between gap-2">
          <h2 class="text-sm text-muted-foreground">{{ heading }}</h2>
          <slot name="options" />
        </div>
        <p v-if="period.fallback && running && !months?.length" class="mt-1 text-sm text-muted-foreground">
          {{ t('overview.noSalary') }}
        </p>
        <p v-if="!months?.length" class="py-4">{{ t('overview.nothing') }}</p>
        <OverviewLeft
          v-for="group in months"
          :key="group.currency"
          :group="group"
          :data="data"
          :period="period"
          :running="running"
          :view="report.view"
          :link="drill"
        />
        <div class="flex items-center justify-between gap-2 pt-5.5">
          <h2 class="font-semibold">{{ t('overview.recent') }}</h2>
          <NuxtLink class="text-sm text-muted-foreground hover:underline" :to="localePath('/transactions')">{{
            t('nav.transactions')
          }}</NuxtLink>
        </div>
        <p v-if="!data.recent?.length">{{ t('overview.noRecent') }}</p>
        <div class="mt-1 divide-y border-t">
          <NuxtLink
            v-for="{ transaction: row, counted_amount, counted_eur } in data.recent?.slice(0, 2)"
            :key="row.id"
            :to="localePath('/transactions/' + row.id)"
            class="flex items-center gap-3 py-2.5"
          >
            <CategoryMark large :mark="mark(row.category_id) ?? {}" /><span
              class="min-w-0 flex-1 wrap-anywhere"
              ><span class="block font-semibold">{{ titleOf(row) }}</span
              ><span class="block text-sm text-muted-foreground"
                ><span class="inline-block first-letter:uppercase">{{
                  nearbyInWords(row.booking_date)
                }}</span>
                · {{ row.account_name }}</span
              ></span
            ><span class="text-right font-semibold"
              ><SignedAmount
                :amount="counted_eur ?? counted_amount"
                :currency="counted_eur ? 'EUR' : row.currency"
              /><span
                v-if="counted_eur && row.currency !== 'EUR'"
                class="block text-xs font-normal text-muted-foreground"
                >{{ signedMoney(counted_amount, row.currency) }}</span
              ></span
            >
          </NuxtLink>
        </div>
      </section>
      <section class="min-w-0 rounded-xl border bg-card p-4.5">
        <h2 class="flex items-center justify-between gap-2 font-semibold">
          {{ t('overview.attention')
          }}<span class="rounded-full border px-2 text-xs font-normal text-muted-foreground">{{
            banks + sorting + (warnings?.length ?? 0)
          }}</span>
        </h2>
        <div class="divide-y">
          <ConsentBanner v-model:count="banks" overview />
          <SortingLink v-model:count="sorting" overview />
          <UiSkeleton v-if="budgets.status.value === 'pending'" class="h-10" />
          <UiButton v-else-if="budgets.error.value" @click="budgets.refetch()"
            >{{ t('nav.budgets') }} · {{ t('states.error.retry') }}</UiButton
          >
          <NuxtLink v-for="budget in warnings" :key="budget.id" class="block" :to="localePath('/budgets')"
            ><AttentionRow
              :mark="mark(budget.category_id)"
              :title="
                budget.state === 'over'
                  ? t('overview.budgetOver', { name: name(budget.category_id) })
                  : t('overview.budgetTight', { name: name(budget.category_id) })
              "
              :detail="
                isNegative(budget.left)
                  ? t('budgets.overBy', { amount: money(withoutSign(budget.left), budget.currency) })
                  : t('budgets.left', { amount: money(budget.left, budget.currency) })
              "
          /></NuxtLink>
        </div>
      </section>
    </div>

    <div class="grid min-w-0 gap-4 @4xl/page-frame:grid-cols-3">
      <section class="min-w-0 rounded-xl border bg-card p-4.5">
        <div class="flex items-center justify-between gap-2">
          <h2 class="font-semibold">
            {{
              running
                ? t('overview.spentSince', { date: dayMonth(period.from) })
                : t('overview.spentIn', { period: periodName(period) })
            }}
          </h2>
          <NuxtLink
            class="text-sm text-muted-foreground hover:underline"
            :aria-label="t('overview.allCategories')"
            :to="
              localePath({
                path: '/statistics',
                query: { view: report.view, ...(running ? {} : { month: period.month }) },
              })
            "
            >{{ t('overview.all') }}</NuxtLink
          >
        </div>
        <div v-for="group in months" :key="group.currency" class="mt-2 divide-y">
          <NuxtLink
            v-for="category in group.spent"
            :key="category.category_ids.join()"
            :to="drill(group.currency, 'spending', category.category_ids)"
            class="flex items-center gap-3 py-3"
          >
            <CategoryMark large :mark="categories.mark(category.category_ids) ?? {}" />
            <span class="grid min-w-0 flex-1 gap-1.5">
              <span class="flex flex-wrap justify-between gap-x-2 font-semibold"
                ><span class="min-w-0 wrap-anywhere">{{ categories.name(category.category_ids) }}</span
                ><span class="tabular-nums">{{ money(category.spent, group.currency) }}</span></span
              ><StatisticsBar
                :color="categories.mark(category.category_ids)?.color ?? 'slate'"
                :length="category.bar"
              />
            </span>
          </NuxtLink>
        </div>
        <p v-if="!months?.some((m) => m.spent.length)" class="mt-2">{{ t('overview.noSpending') }}</p>
      </section>
      <section class="min-w-0 rounded-xl border bg-card p-4.5">
        <div class="flex items-center justify-between gap-2">
          <h2 class="font-semibold">{{ t('overview.next') }}</h2>
          <NuxtLink
            class="text-sm text-muted-foreground hover:underline"
            :to="
              localePath({
                path: '/contracts',
                query: { view: report.view, account_id: report.account_id },
              })
            "
            >{{ t('nav.contracts') }}</NuxtLink
          >
        </div>
        <p v-if="!data.next?.length" class="mt-2">{{ t('overview.noNext') }}</p>
        <div class="mt-2 divide-y">
          <PaymentLink
            v-for="(line, index) in data.next?.slice(0, 4)"
            :key="index"
            :line="line"
            :view="report.view"
          />
        </div>
      </section>
      <section class="min-w-0 rounded-xl border bg-card p-4.5">
        <div class="flex items-center justify-between gap-2">
          <h2 class="font-semibold">{{ t('netWorth.title') }}</h2>
          <NuxtLink
            class="text-sm text-muted-foreground hover:underline"
            :to="localePath({ path: '/net-worth', query: { view: report.view } })"
            >{{ t('netWorth.course.title') }}</NuxtLink
          >
        </div>
        <UiSkeleton v-if="net.status.value === 'pending'" class="h-16" />
        <UiButton v-else-if="net.error.value" @click="net.refetch()">{{ t('states.error.retry') }}</UiButton>
        <p v-else-if="!worth?.length">{{ t('netWorth.empty.title') }}</p>
        <div v-for="c in worth" :key="c.currency" class="min-w-0">
          <p class="mt-1 text-2xl font-semibold tabular-nums wrap-anywhere">
            {{ c.current ? money(c.current.amount, c.currency) : t('netWorth.noMonth') }}
          </p>
          <p v-if="c.change" class="text-sm text-muted-foreground">
            {{
              running
                ? t('overview.changeSince', {
                    amount: signedMoney(c.change, c.currency),
                    date: dayMonth(period.from),
                  })
                : t('overview.changeIn', {
                    amount: signedMoney(c.change, c.currency),
                    period: periodName(period),
                  })
            }}
          </p>
          <StatisticsBalances
            compact
            :balances="c.months"
            :currency="c.currency"
            :title="t('netWorth.course.title')"
            :chart-label="t('netWorth.course.chart')"
            :series-name="t('netWorth.figure.total')"
          />
        </div>
      </section>
    </div>
  </div>
</template>
