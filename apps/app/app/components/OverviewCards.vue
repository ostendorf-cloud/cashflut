<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Figure, StatisticsView } from '~/utils/statistics'
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{
  data: Schemas['MoneyOverview']
  report: { month: string; view: StatisticsView; account_id?: string }
}>()
const { t } = useI18n()
const { day, nearby, money, signedMoney, monthName } = useFormat()
const { titleOf } = useTitle()
const localePath = useLocalePath()

const banks = ref(0)
const sorting = ref(0)
const colors = ['var(--category-amber-fill)', 'var(--category-blue-fill)', 'var(--category-green-fill)']
const categories = useStatisticsCategoryName(() => props.report.view)
const { mark, name } = useCategories()
const scope = computed(() => ({ view: props.report.view, account_id: props.report.account_id }))
const accounts = useAccountsQuery()
function paymentView(id: string | undefined) {
  return accounts.data.value?.items.find((account) => account.id === id)?.space.kind === 'household'
    ? 'household'
    : props.report.view
}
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
      reporting: 'EUR',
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
          class="flex h-3 gap-px overflow-hidden rounded-md"
        >
          <div
            v-for="(width, i) in group.parts"
            :key="i"
            class="rounded-sm"
            :style="{ width: width + '%', backgroundColor: colors[i] }"
          />
        </div>
        <div class="flex flex-wrap gap-3 text-sm">
          <NuxtLink
            v-for="(figure, i) in ['spending', 'saved', 'after_saving'] as const"
            :key="figure"
            :to="drill(group.currency, figure)"
            class="flex items-center gap-1 tabular-nums hover:underline"
          >
            <span class="size-2.5 rounded-full" :style="{ backgroundColor: colors[i] }" />{{
              t(`statistics.figure.${figure}`)
            }}
            {{ money(figure === 'after_saving' ? group.remainder : group[figure], group.currency) }}
          </NuxtLink>
        </div>
        <NuxtLink
          class="block text-sm text-muted-foreground hover:underline"
          :to="drill(group.currency, 'income')"
          >{{ t('statistics.figure.income') }} {{ money(group.income, group.currency) }}</NuxtLink
        >
      </div>
      <div class="flex justify-between gap-2 pt-5">
        <h2 class="font-semibold">{{ t('overview.recent') }}</h2>
        <NuxtLink class="text-sm text-muted-foreground hover:underline" :to="localePath('/transactions')">{{
          t('nav.transactions')
        }}</NuxtLink>
      </div>
      <p v-if="!data.recent?.length">{{ t('statistics.empty.title') }}</p>
      <NuxtLink
        v-for="{ transaction: row, counted_amount, counted_eur } in data.recent"
        :key="row.id"
        :to="localePath('/transactions/' + row.id)"
        class="flex flex-wrap items-center gap-2 border-b py-2"
      >
        <CategoryMark :mark="mark(row.category_id) ?? {}" /><span class="min-w-0 flex-1 break-words"
          >{{ titleOf(row)
          }}<small class="block text-muted-foreground"
            >{{ nearby(row.booking_date) }} · {{ row.account_name }}</small
          ></span
        ><span
          ><SignedAmount
            :amount="counted_eur ?? counted_amount"
            :currency="counted_eur ? 'EUR' : row.currency"
          /><span v-if="counted_eur && row.currency !== 'EUR'" class="block text-xs text-muted-foreground">{{
            signedMoney(counted_amount, row.currency)
          }}</span></span
        >
      </NuxtLink>
    </section>
    <section class="min-w-0 space-y-3 rounded-xl border bg-card p-4">
      <h2 class="flex justify-between font-semibold">
        {{ t('overview.attention')
        }}<span class="rounded-full border px-2 text-sm">{{
          banks + sorting + (warnings?.length ?? 0)
        }}</span>
      </h2>
      <ConsentBanner v-model:count="banks" overview />
      <SortingLink v-model:count="sorting" overview />
      <UiSkeleton v-if="budgets.status.value === 'pending'" class="h-10" />
      <UiButton v-else-if="budgets.error.value" @click="budgets.refetch()"
        >{{ t('nav.budgets') }} · {{ t('states.error.retry') }}</UiButton
      >
      <NuxtLink v-for="budget in warnings" :key="budget.id" class="block" :to="localePath('/budgets')"
        ><AttentionRow
          :mark="mark(budget.category_id)"
          :title="name(budget.category_id)"
          :detail="t(budgetStateKey(budget.state)) + ' · ' + money(budget.left, budget.currency)"
      /></NuxtLink>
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
          <CategoryMark :mark="categories.mark(category.category_ids) ?? {}" /><span
            class="min-w-0 flex-1 break-words"
            >{{ categories.name(category.category_ids)
            }}<StatisticsBar
              :color="categories.mark(category.category_ids)?.color ?? 'slate'"
              :length="group.bars[group.categories.indexOf(category)] ?? 0" /></span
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
        class="flex items-center gap-2 border-b py-3 wrap-anywhere"
        :to="
          localePath({
            path: '/contracts',
            query: {
              view: paymentView(line.account_id),
              account_id: line.account_id,
              payment: line.target_id,
            },
          })
        "
        ><CategoryMark
          :mark="
            line.kind === 'income' || line.kind === 'estimate'
              ? { icon: 'banknote', color: 'green' }
              : line.kind === 'saving'
                ? { icon: 'landmark', color: 'blue' }
                : { icon: 'file', color: 'violet' }
          "
        /><span class="min-w-0 flex-1"
          >{{ line.name
          }}<small class="block text-muted-foreground">{{ line.due && nearby(line.due) }}</small></span
        ><span class="text-right"
          ><SignedAmount v-if="line.amount" :amount="line.amount" :currency="line.currency" />
          <small v-if="line.original_amount && line.original_currency" class="block text-muted-foreground">{{
            signedMoney(line.original_amount, line.original_currency)
          }}</small></span
        ></NuxtLink
      >
      <UiSkeleton v-if="recurring.status.value === 'pending'" class="h-10" />
      <UiButton v-else-if="recurring.error.value" @click="recurring.refetch()"
        >{{ t('contracts.sums.fixedPerMonth') }} · {{ t('states.error.retry') }}</UiButton
      >
      <NuxtLink
        v-for="c in fixed"
        :key="c.currency"
        class="block py-3 text-sm text-muted-foreground hover:underline"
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
          class="block text-2xl font-semibold hover:underline"
          >{{ c.current ? money(c.current.amount, c.currency) : t('netWorth.noMonth') }}</NuxtLink
        >
        <span v-if="c.change" class="block text-sm text-muted-foreground">{{
          t('overview.change', { amount: signedMoney(c.change, c.currency) })
        }}</span>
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
  <details v-if="data.upcoming.length">
    <summary class="cursor-pointer py-3">{{ t('overview.upcoming') }}</summary>
    <NuxtLink
      v-for="(line, index) in data.upcoming"
      :key="index"
      :to="
        localePath({
          path: '/contracts',
          query: { view: paymentView(line.account_id), account_id: line.account_id, payment: line.target_id },
        })
      "
      class="block py-2 wrap-anywhere"
      >{{ line.due && day(line.due) }} · {{ line.name }} ·
      {{ line.amount && money(line.amount, line.currency) }}
      <small v-if="line.original_amount && line.original_currency" class="text-muted-foreground">{{
        money(line.original_amount, line.original_currency)
      }}</small>
      <span v-if="line.kind === 'estimate'">{{ t('overview.kind.estimate') }}</span></NuxtLink
    >
  </details>
</template>
