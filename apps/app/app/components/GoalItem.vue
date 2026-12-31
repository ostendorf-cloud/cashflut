<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { goalStateKey, savedPercent, savedLength } from '~/utils/goal'

// One goal with what of it is saved.
const props = defineProps<{ goal: Schemas['Goal'] }>()
const emit = defineEmits<{ change: []; remove: [] }>()
const { t } = useI18n()
const { money, day, percent } = useFormat()

const amount = (value: string) => money(value, props.goal.currency)
const accounts = useAccountsQuery()
const linked = computed(() => accounts.data.value?.items.find((a) => a.id === props.goal.account_id))
const nameId = useId()
</script>

<template>
  <li
    class="relative flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-5 hover:border-primary"
    :aria-labelledby="nameId"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-x-4">
      <h2 :id="nameId" class="min-w-0 font-semibold wrap-anywhere">
        <CustomDetailPanel
          :title="goal.name"
          :address="{ key: 'goal', value: goal.id }"
          :close-label="t('dialog.close')"
        >
          <template #trigger
            ><button
              type="button"
              class="text-left after:absolute after:inset-0 focus-visible:after:ring-2 focus-visible:after:ring-ring"
              :aria-label="t('reports.details', { name: goal.name })"
            >
              <CustomMark
                :tone="reportTone(goal.id)"
                :color-key="goal.id"
                :initials="goal.name.slice(0, 1)"
              />
              {{ goal.name }}
            </button></template
          >
          <template #default="{ close }"
            ><p>{{ t('goals.target', { amount: amount(goal.amount) }) }}</p>
            <p v-if="linked">{{ linked.name }}</p>
            <p v-else-if="goal.state === 'unlinked'">{{ t('goals.accountGone') }}</p>
            <p v-else-if="!goal.account_id">{{ t('reports.manual') }}</p>
            <p v-if="goal.saved">
              {{ amount(goal.saved) }} {{ t('goals.savedOf', { amount: amount(goal.amount) }) }}
            </p>
            <p v-if="goal.due_on">{{ t('goals.dueOn', { date: day(goal.due_on) }) }}</p>
            <p v-if="goal.per_month">{{ t('goals.perMonth', { amount: amount(goal.per_month) }) }}</p>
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
      <UiBadge :variant="goal.state === 'overdue' || goal.state === 'unlinked' ? 'destructive' : 'secondary'">
        {{ t(goalStateKey(goal.state)) }}
      </UiBadge>
    </div>
    <p v-if="linked" class="text-sm text-muted-foreground">{{ linked.name }}</p>
    <p v-else-if="!goal.account_id && goal.state !== 'unlinked'" class="text-sm text-muted-foreground">
      {{ t('reports.manual') }}
    </p>
    <template v-if="goal.saved !== null">
      <p>
        <span class="font-semibold">{{ amount(goal.saved) }}</span>
        {{ t('goals.savedOf', { amount: amount(goal.amount) }) }}
      </p>
      <div class="flex items-center gap-2">
        <StatisticsBar :tone="reportTone(goal.id)" :length="savedLength(goal)" /><span
          class="shrink-0 text-sm whitespace-nowrap tabular-nums"
          >{{ percent(savedPercent(goal)) }}</span
        >
      </div>
    </template>
    <template v-else>
      <p>{{ t('goals.target', { amount: amount(goal.amount) }) }}</p>
      <p class="text-sm">
        {{ goal.state === 'unlinked' ? t('goals.accountGone') : t('goals.balanceUnknown') }}
      </p>
    </template>
    <p v-if="goal.due_on" class="text-sm text-muted-foreground">
      {{ t('goals.dueOn', { date: day(goal.due_on) }) }}
    </p>
    <p v-if="goal.per_month !== null" class="font-medium">
      {{ t('goals.perMonth', { amount: amount(goal.per_month) }) }}
    </p>
    <p v-if="goal.interest !== null" class="text-sm text-muted-foreground">
      {{
        goal.after_tax
          ? t('interestTax.goal', { amount: amount(goal.interest), tax: amount(goal.estimated_tax) })
          : t('goals.interest', { amount: amount(goal.interest) })
      }}
    </p>
  </li>
</template>
