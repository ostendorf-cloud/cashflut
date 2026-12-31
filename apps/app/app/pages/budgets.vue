<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { periods } from '~/utils/budget'

const { t } = useI18n()
const notify = useNotify()
const { spaceId, options: spaces } = useSpaceChoice()
const { name } = useCategories()
const query = useBudgetsQuery()
const { money } = useFormat()
const totals = computed(() => query.data.value?.monthly.filter((s) => s.space_id === spaceId.value) ?? [])
const { deleteBudget } = useMutations()
useHead({ title: () => t('budgets.title') })

type Budget = Schemas['Budget']

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const sections = computed(() =>
  periods
    .map((period) => ({ period, items: shown.value.filter((item) => item.period === period) }))
    .filter((section) => section.items.length > 0),
)
const status = computed(() => pickViewStatus(query.status.value, shown.value.length))

const dialogOpen = ref(false)
const editing = ref<Budget | null>(null)

function start(budget: Budget | null) {
  editing.value = budget
  dialogOpen.value = true
}

const deleteOpen = ref(false)
const deleting = ref<Budget | null>(null)

function startDelete(budget: Budget) {
  deleting.value = budget
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  try {
    await deleteBudget.mutateAsync(deleting.value.id)
    notify.success(t('budgets.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    :title="t('budgets.title')"
    :description="t('budgets.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('budgets.empty.title')"
    :empty-text="t('budgets.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <SelectField
        v-if="spaces.length > 1"
        v-model="spaceId"
        class="max-w-44"
        :label="t('budgets.space')"
        :options="spaces"
      />
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>

    <template #empty-action>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>

    <div v-for="summary in totals" :key="summary.currency" class="grid gap-2">
      <dl class="grid grid-cols-2 rounded-xl border bg-card xl:grid-cols-4">
        <div
          v-for="field in ['limits', 'available', 'spent', 'remaining'] as const"
          :key="field"
          class="min-w-0 p-4 wrap-anywhere"
        >
          <dt class="text-sm text-muted-foreground">{{ t(`reports.${field}`) }}</dt>
          <dd class="text-xl font-semibold">{{ money(summary[field], summary.currency) }}</dd>
        </div>
      </dl>
      <p>{{ t('reports.over', { over: summary.over, count: summary.count }) }}</p>
    </div>
    <section
      v-for="section in sections"
      :key="section.period"
      class="flex min-w-0 flex-col gap-3"
      :aria-labelledby="`budgets-${section.period}`"
    >
      <h2 :id="`budgets-${section.period}`" class="font-semibold">
        {{ t(`budgets.section.${section.period}`) }}
      </h2>
      <ul class="grid gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        <BudgetItem
          v-for="budget in section.items"
          :key="budget.id"
          :budget="budget"
          @change="start(budget)"
          @remove="startDelete(budget)"
        />
      </ul>
    </section>

    <template #dialogs>
      <BudgetDialog v-model:open="dialogOpen" :space-id="spaceId" :budget="editing" />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('budgets.delete.title', { name: deleting ? name(deleting.category_id) : '' })"
        :description="t('budgets.delete.text')"
        :confirm-label="t('budgets.delete.confirm')"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>
