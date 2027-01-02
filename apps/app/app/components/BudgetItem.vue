<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { budgetSpending, budgetStateKey, isSomething, spentLength, withoutSign } from '~/utils/budget'

// One budget with what is spent of it, in the list of its period.
const props = defineProps<{ budget: Schemas['Budget']; salary?: boolean }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const { t } = useI18n()
const { money } = useFormat()
const { name, mark } = useCategories()
const session = useSessionStore()

const spending = computed(() => budgetSpending(props.budget, session.household?.id))
const { list } = useStatisticsLinks(() => spending.value.choice)

const title = computed(() => name(props.budget.category_id))
const amount = (value: string) => money(value, props.budget.currency)
const nameId = useId()
const barColor = computed(() =>
  reportColor(
    props.budget.state === 'over' ? 'red' : props.budget.state === 'tight' ? 'amber' : 'green',
    true,
  ),
)
const facts = computed(() => {
  const b = props.budget
  const end = b.period === 'monthly' && props.salary ? 'salary' : b.period
  return [
    { label: t('reports.limit'), value: amount(b.amount) },
    ...(isSomething(b.carried)
      ? [{ label: t(props.salary ? 'budgets.carriedPeriods' : 'budgets.carried'), value: amount(b.carried) }]
      : []),
    { label: t('reports.available'), value: amount(b.available) },
    { label: t('reports.spent'), value: amount(b.spent) },
    { label: t('reports.remaining'), value: amount(b.left) },
    {
      label: t(`budgets.expected.${end}`),
      value: b.expected === null ? t(`budgets.noExpectation.${end}`) : amount(b.expected),
    },
  ]
})
</script>

<template>
  <li
    class="relative flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-5 hover:border-primary"
    :aria-labelledby="nameId"
  >
    <div class="flex items-center justify-between gap-2">
      <h3 :id="nameId" class="min-w-0 font-semibold wrap-anywhere">
        <CustomDetailPanel
          :title="title"
          :address="{ key: 'budget', value: budget.id }"
          :close-label="t('dialog.close')"
        >
          <template #trigger
            ><button
              type="button"
              class="flex items-center gap-3 text-left after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring"
              :aria-label="t('reports.details', { name: title })"
            >
              <CategoryMark :mark="mark(budget.category_id)" /><span
                >{{ title
                }}<span class="block text-sm font-normal text-muted-foreground"
                  >{{ t(`budgets.period.${budget.period}`)
                  }}<template v-if="budget.carry_over"> · {{ t('reports.available') }}</template></span
                ></span
              >
            </button></template
          >
          <template #default="{ close }"
            ><dl class="divide-y">
              <div v-for="row in facts" :key="row.label" class="flex justify-between gap-3 py-3">
                <dt>{{ row.label }}</dt>
                <dd class="text-right font-semibold">{{ row.value }}</dd>
              </div>
            </dl>
            <StatisticsBar :fill="barColor" :length="spentLength(budget)" /><StatisticsAmount
              v-if="isSomething(budget.spent)"
              :to="list(spending.filter, budget.missing_limit, budget.period === 'yearly')"
              :label="t('budgets.open', { name: title, amount: amount(budget.spent) })"
              >{{ t('reports.showBookings') }}</StatisticsAmount
            >
            <div class="flex flex-wrap gap-2">
              <UiButton
                variant="outline"
                size="sm"
                class="max-md:h-11"
                @click="
                  () => {
                    close()
                    emit('change')
                  }
                "
              >
                {{ t('budgets.change') }}
                <span class="sr-only">{{ title }}</span>
              </UiButton>
              <UiButton
                variant="outline"
                size="sm"
                class="max-md:h-11"
                @click="
                  () => {
                    close()
                    emit('remove')
                  }
                "
              >
                {{ t('budgets.delete.action') }}
                <span class="sr-only">{{ title }}</span>
              </UiButton>
            </div>
          </template>
        </CustomDetailPanel>
      </h3>
      <UiBadge variant="outline"
        ><span
          class="size-2 rounded-full"
          :class="
            budget.state === 'over'
              ? 'bg-destructive'
              : budget.state === 'tight'
                ? 'bg-(--category-amber-fill)'
                : 'bg-primary'
          "
        />
        {{ t(budgetStateKey(budget.state)) }}
      </UiBadge>
    </div>
    <p class="order-1 text-2xl font-semibold">
      {{
        isNegative(budget.left)
          ? t('budgets.overBy', { amount: amount(withoutSign(budget.left)) })
          : t('budgets.left', { amount: amount(budget.left) })
      }}
    </p>
    <StatisticsBar class="order-2" :fill="barColor" :length="spentLength(budget)" />
    <div class="order-3 flex flex-wrap justify-between gap-1 text-xs text-muted-foreground">
      <span
        ><StatisticsAmount
          class="relative"
          :to="
            isSomething(budget.spent)
              ? list(spending.filter, budget.missing_limit, budget.period === 'yearly')
              : null
          "
          :label="
            isSomething(budget.spent)
              ? t('budgets.open', { name: title, amount: amount(budget.spent) })
              : undefined
          "
          >{{ amount(budget.spent) }}</StatisticsAmount
        >
        {{ t('budgets.spentOf', { amount: amount(budget.available) }) }}</span
      >
      <span v-if="budget.expected" class="self-center">{{
        t('reports.estimate', { amount: amount(budget.expected) })
      }}</span>
    </div>
  </li>
</template>
