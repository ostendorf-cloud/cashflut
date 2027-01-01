<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleCheck, CircleAlert } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'
import { goalCurrencies } from '~/utils/goal'

const { t } = useI18n()
const notify = useNotify()
const counting = useHouseholdCounting()
const localePath = useLocalePath()
const session = useSessionStore()
const { money } = useFormat()
const { spaceId, options: spaces } = useSpaceChoice()
const query = useGoalsQuery()
const { deleteGoal } = useMutations()
useHead({ title: () => t('goals.title') })

type Goal = Schemas['Goal']

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const status = computed(() => pickViewStatus(query.status.value, shown.value.length))

// The verdict comes from the forecast of the view that belongs to the space.
const household = computed(() => spaceId.value === session.household?.id)
const view = computed(() => (household.value ? 'household' : 'person'))
const forecast = useForecastQuery(view)
const verdicts = computed(() => {
  if (!forecast.data.value) return []
  return goalCurrencies(
    shown.value
      .filter((g) => !g.missing_rate)
      .map((g) => ({ ...g, currency: g.amount_eur ? 'EUR' : g.currency })),
  ).map((currency) => {
    const found = forecast.data.value?.currencies.find((item) => item.currency === currency)
    const link = { path: localePath('/forecast'), query: { view: view.value, currency } }
    if (!found?.goals_per_month || found.left_per_month === null) {
      return {
        currency,
        link,
        title: t('forecast.title'),
        enough: false,
        text: t('goals.verdict.noForecast', { currency }),
      }
    }
    const values = {
      need: money(found.goals_per_month, currency),
      left: money(found.left_per_month, currency),
    }
    const need = household.value ? t('goals.verdict.needHousehold', values) : t('goals.verdict.need', values)
    const verdict = found.goals_state === 'enough' ? t('goals.verdict.enough') : t('goals.verdict.short')
    return {
      currency,
      link,
      title: verdict,
      enough: found.goals_state === 'enough',
      text: `${need} ${t('goals.verdict.expected', values)}`,
    }
  })
})

const dialogOpen = ref(false)
const editing = ref<Goal | null>(null)

function start(goal: Goal | null) {
  editing.value = goal
  dialogOpen.value = true
}

const deleteOpen = ref(false)
const deleting = ref<Goal | null>(null)

function startDelete(goal: Goal) {
  deleting.value = goal
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  try {
    await deleteGoal.mutateAsync(deleting.value.id)
    notify.success(t('goals.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    report-actions
    :title="t('goals.title')"
    :description="
      !household && counting.data.value?.mode === 'contributions'
        ? t('counting.goals')
        : t('goals.description')
    "
    :status="status"
    :error="query.error.value"
    :empty-title="t('goals.empty.title')"
    :empty-text="t('goals.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <SelectField
        v-if="spaces.length > 1"
        v-model="spaceId"
        class="w-32 [&_label]:sr-only"
        :label="t('goals.space')"
        :options="spaces"
      />
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('goals.create') }}</UiButton>
    </template>

    <template #empty-action>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('goals.create') }}</UiButton>
    </template>

    <!-- The wrapper keeps the verdicts apart from the goals. The layout check compares the rows of
         two lists that follow each other. -->
    <div v-if="verdicts.length > 0">
      <ul class="flex flex-col gap-2">
        <li
          v-for="item in verdicts"
          :key="item.currency"
          class="flex flex-wrap items-center gap-3 rounded-xl border bg-card p-5"
        >
          <ReportMark :tone="item.enough ? 'green' : 'amber'"
            ><component :is="item.enough ? CircleCheck : CircleAlert" class="size-5"
          /></ReportMark>
          <div class="grow basis-24">
            <strong>{{ item.title }}</strong>
            <p class="text-sm text-muted-foreground">{{ item.text }}</p>
          </div>
          <UiButton as-child class="max-w-full whitespace-normal max-md:w-full" variant="outline"
            ><NuxtLink :to="item.link">
              {{ t('goals.verdict.open') }}
              <span class="sr-only">{{ item.currency }}</span>
            </NuxtLink></UiButton
          >
        </li>
      </ul>
    </div>
    <ul class="grid gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
      <GoalItem
        v-for="goal in shown"
        :key="goal.id"
        :goal="goal"
        @change="start(goal)"
        @remove="startDelete(goal)"
      />
    </ul>

    <template #dialogs>
      <GoalDialog v-model:open="dialogOpen" :space-id="spaceId" :goal="editing" />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('goals.delete.title', { name: deleting?.name ?? '' })"
        :description="t('goals.delete.text')"
        :confirm-label="t('goals.delete.confirm')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>
