<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Target, CircleCheck, Link2Off } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'
import { goalStateKey, savedPercent, savedLength } from '~/utils/goal'

// One goal with what of it is saved.
const props = defineProps<{ goal: Schemas['Goal'] }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const { t } = useI18n()
const { money, day, percent } = useFormat()

const amount = (value: string, eur?: string) => money(eur ?? value, eur ? 'EUR' : props.goal.currency)
const accounts = useAccountsQuery()
const linked = computed(() => accounts.data.value?.items.find((a) => a.id === props.goal.account_id))
const source = computed(() => {
  const goal = props.goal
  if (goal.state === 'unlinked') return t('goals.state.unlinked')
  if (!goal.account_id) return t('reports.manual')
  if (linked.value) return linked.value.name
  return accounts.error.value || accounts.data.value ? t('reports.accountUnavailable') : t('states.loading')
})
const nameId = useId()
</script>

<template>
  <li
    class="relative flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-5 hover:border-primary"
    :aria-labelledby="nameId"
  >
    <div class="flex items-center justify-between gap-2">
      <h2 :id="nameId" class="min-w-0 font-semibold wrap-anywhere">
        <CustomDetailPanel
          :title="goal.name"
          :address="{ key: 'goal', value: goal.id }"
          :close-label="t('dialog.close')"
        >
          <template #trigger
            ><button
              type="button"
              class="flex items-center gap-3 text-left after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring"
              :aria-label="t('reports.details', { name: goal.name })"
            >
              <ReportMark :tone="reportTone(goal.id)"
                ><component
                  :is="goal.state === 'reached' ? CircleCheck : goal.state === 'unlinked' ? Link2Off : Target"
                  class="size-5"
              /></ReportMark>
              <span
                >{{ goal.name
                }}<span class="block text-sm font-normal text-muted-foreground"
                  >{{ source
                  }}<template v-if="goal.due_on">
                    · {{ t('goals.dueOn', { date: day(goal.due_on) }) }}</template
                  ></span
                ></span
              >
            </button></template
          >
          <template #default="{ close }"
            ><dl class="divide-y">
              <div
                v-for="row in [
                  [t('reports.linked'), goal.state === 'unlinked' ? t('goals.accountGone') : source],
                  [t('reports.target'), amount(goal.amount, goal.amount_eur)],
                  [
                    t('statistics.figure.saved'),
                    goal.saved ? amount(goal.saved, goal.saved_eur) : t('goals.balanceUnknown'),
                  ],
                  [
                    goal.after_tax ? t('interestTax.goal') : t('goals.interest'),
                    goal.interest !== null ? amount(goal.interest, goal.interest_eur) : null,
                  ],
                  [
                    t('reports.tax'),
                    goal.interest !== null && goal.after_tax
                      ? amount(goal.estimated_tax, goal.estimated_tax_eur)
                      : null,
                  ],
                  [t('reports.date'), goal.due_on ? day(goal.due_on) : null],
                  [t('reports.monthly'), goal.per_month ? amount(goal.per_month, goal.per_month_eur) : null],
                ].filter((v) => v[1])"
                :key="row[0] ?? ''"
                class="flex justify-between gap-3 py-3"
              >
                <dt>{{ row[0] }}</dt>
                <dd class="text-right font-semibold">{{ row[1] }}</dd>
              </div>
            </dl>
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
                {{ goal.state === 'unlinked' ? t('goals.chooseAgain') : t('goals.change') }}
                <span class="sr-only">{{ goal.name }}</span>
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
                {{ t('goals.delete.action') }}
                <span class="sr-only">{{ goal.name }}</span>
              </UiButton>
            </div>
          </template>
        </CustomDetailPanel>
      </h2>
      <span v-if="goal.amount_eur && goal.currency !== 'EUR'" class="text-xs text-muted-foreground">{{
        money(goal.amount, goal.currency)
      }}</span>
      <strong v-if="goal.saved !== null" class="shrink-0">{{ percent(savedPercent(goal)) }}</strong>
    </div>
    <StatisticsBar
      v-if="goal.saved !== null || goal.state === 'unlinked'"
      :fill="reportColor(reportTone(goal.id), true)"
      :length="goal.state === 'unlinked' ? 0 : savedLength(goal)"
    />
    <div class="flex justify-between gap-2 text-xs text-muted-foreground">
      <span v-if="goal.saved !== null"
        ><strong class="text-foreground">{{ amount(goal.saved, goal.saved_eur) }}</strong>
        {{ t('goals.savedOf', { amount: amount(goal.amount, goal.amount_eur) }) }}</span
      ><span v-else>{{ t('goals.target', { amount: amount(goal.amount, goal.amount_eur) }) }}</span>
      <span
        class="text-right"
        :class="{
          'text-destructive': goal.state === 'overdue',
          'text-(color:--payment-in)': goal.state === 'reached',
        }"
        >{{
          goal.state === 'open' && goal.per_month
            ? t('goals.perMonth', { amount: amount(goal.per_month, goal.per_month_eur) })
            : goal.state === 'unlinked'
              ? t('goals.chooseAgain')
              : t(goalStateKey(goal.state))
        }}</span
      >
    </div>
  </li>
</template>
