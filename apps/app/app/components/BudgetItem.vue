<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { budgetSpending, budgetStateKey, isSomething, spentLength, withoutSign } from '~/utils/budget'

// One budget with what is spent of it, in the list of its period.
const props = defineProps<{ budget: Schemas['Budget'] }>()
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
</script>

<template>
  <li
    class="relative flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-5 hover:border-primary"
    :aria-labelledby="nameId"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-x-4">
      <h3 :id="nameId" class="min-w-0 font-semibold wrap-anywhere">
        <CustomDetailPanel
          :title="title"
          :address="{ key: 'budget', value: budget.id }"
          :close-label="t('dialog.close')"
        >
          <template #trigger
            ><button
              type="button"
              class="text-left after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring"
              :aria-label="t('reports.details', { name: title })"
            >
              <CategoryMark :mark="mark(budget.category_id)" /> {{ title }}
            </button></template
          >
          <template #default="{ close }"
            ><p>
              {{ amount(budget.spent) }} {{ t('budgets.spentOf', { amount: amount(budget.available) }) }}
            </p>
            <StatisticsBar
              :color="mark(budget.category_id)?.color"
              :length="spentLength(budget)"
            /><StatisticsAmount
              v-if="isSomething(budget.spent)"
              :to="list(spending.filter)"
              :label="t('budgets.open', { name: title, amount: amount(budget.spent) })"
              >{{ t('budgets.open', { name: title, amount: amount(budget.spent) }) }}</StatisticsAmount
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
      <UiBadge
        :variant="
          budget.state === 'over' ? 'destructive' : budget.state === 'tight' ? 'default' : 'secondary'
        "
      >
        {{ t(budgetStateKey(budget.state)) }}
      </UiBadge>
    </div>
    <p class="order-2 flex flex-wrap items-center gap-x-1">
      <StatisticsAmount
        v-if="isSomething(budget.spent)"
        class="relative"
        :to="list(spending.filter)"
        :label="t('budgets.open', { name: title, amount: amount(budget.spent) })"
      >
        <span class="font-semibold">{{ amount(budget.spent) }}</span> </StatisticsAmount
      ><span v-else>{{ amount(budget.spent) }}</span>
      <span>{{ t('budgets.spentOf', { amount: amount(budget.available) }) }}</span>
    </p>
    <StatisticsBar :color="mark(budget.category_id)?.color" :length="spentLength(budget)" />
    <p class="order-1 text-xl font-semibold">
      {{
        isNegative(budget.left)
          ? t('budgets.overBy', { amount: amount(withoutSign(budget.left)) })
          : t('budgets.left', { amount: amount(budget.left) })
      }}
    </p>
    <p v-if="isSomething(budget.carried)" class="order-3 text-sm text-muted-foreground">
      {{ t('budgets.carried', { amount: amount(budget.carried) }) }}
    </p>
    <p class="order-3 text-sm text-muted-foreground">
      {{
        budget.expected === null
          ? t(`budgets.noExpectation.${budget.period}`)
          : t(`budgets.expected.${budget.period}`, { amount: amount(budget.expected) })
      }}
    </p>
  </li>
</template>
