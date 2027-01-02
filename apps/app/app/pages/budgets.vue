<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Plus } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'
import { periods } from '~/utils/budget'

const { t } = useI18n()
const notify = useNotify()
const counting = useHouseholdCounting()
const { spaceId, options: spaces } = useSpaceChoice()
const { name } = useCategories()
const query = useBudgetsQuery(spaceId)
const { money, monthOnly, day, percent } = useFormat()
const { periodName } = usePeriodNames()
function used(spent: string, limits: string) {
  const change = percentage(spent, limits)
  return change === null ? null : percent(change)
}
const totals = computed(() => query.data.value?.monthly.filter((s) => s.space_id === spaceId.value) ?? [])
const { deleteBudget } = useMutations()
useHead({ title: () => t('budgets.title') })

type Budget = Schemas['Budget']

const shown = computed(() =>
  (query.data.value?.items ?? []).filter((item) => item.space_id === spaceId.value),
)
const monthlyPeriod = computed(() => {
  const period = query.data.value?.period
  if (!period || !shown.value.some((budget) => budget.period === 'monthly')) return null
  const next = nextDay(period.to)
  const todayUTC = new Date().toISOString().slice(0, 10)
  const tomorrow = Date.parse(next) - Date.parse(todayUTC) === 86400000
  const limit = isCalendarMonth(period)
    ? t('reports.monthLimit', { month: monthOnly(period.month) })
    : t('reports.periodLimit', { period: periodName(period) })
  return { limit, next, tomorrow }
})
const sections = computed(() =>
  periods
    .map((period) => ({ period, items: shown.value.filter((item) => item.period === period) }))
    .filter((section) => section.items.length > 0),
)
function attention(currency: string) {
  const over = shown.value.filter(
    (b) => b.currency === currency && b.period === 'monthly' && b.state === 'over',
  )
  return over.length === 1 ? name(over[0]!.category_id) : null
}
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
    report-actions
    :title="t('budgets.title')"
    :description="
      spaceId === spaces[0]?.value && counting.data.value?.mode === 'contributions'
        ? t('counting.budgets')
        : t('budgets.description')
    "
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
        class="w-32 [&_label]:sr-only"
        :label="t('budgets.space')"
        :options="spaces"
      />
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>

    <template #empty-action>
      <UiButton class="max-md:h-11" @click="start(null)">{{ t('budgets.create') }}</UiButton>
    </template>

    <ExcludedBookings :count="query.data.value?.excluded_bookings" />
    <p v-if="shown.some((item) => item.missing_limit)" class="text-sm text-muted-foreground">
      {{ t('rates.incomplete') }}
    </p>
    <div v-for="summary in totals" :key="summary.currency" class="grid gap-2">
      <dl v-if="monthlyPeriod" class="grid grid-cols-2 rounded-xl border bg-card xl:grid-cols-4">
        <div
          v-for="field in ['limits', 'spent', 'remaining'] as const"
          :key="field"
          class="min-w-0 p-4 wrap-anywhere"
        >
          <dt class="text-sm text-muted-foreground">
            {{
              field === 'limits'
                ? monthlyPeriod.limit
                : field === 'remaining'
                  ? t('reports.free')
                  : t('reports.spent')
            }}
          </dt>
          <dd
            class="text-xl font-semibold"
            :class="
              field === 'remaining' && !summary.remaining.startsWith('-') && 'text-(color:--payment-in)'
            "
          >
            {{ money(summary[field], summary.currency) }}
          </dd>
          <dd
            class="text-sm text-muted-foreground"
            :title="
              field === 'limits' && !sameAmount(summary.limits, summary.available)
                ? t('reports.available') + ' · ' + money(summary.available, summary.currency)
                : undefined
            "
          >
            <span v-if="field === 'limits' && !sameAmount(summary.limits, summary.available)" class="sr-only"
              >{{ t('reports.available') }} {{ money(summary.available, summary.currency) }}</span
            >
            {{
              field === 'limits'
                ? t('reports.count', summary.count)
                : field === 'spent'
                  ? t('reports.used', { percent: used(summary.spent, summary.limits) })
                  : monthlyPeriod.tomorrow
                    ? t('reports.tomorrow')
                    : t('reports.until', { date: day(monthlyPeriod.next) })
            }}
          </dd>
        </div>
        <div class="p-4">
          <dt class="text-sm text-muted-foreground">{{ t('reports.attention') }}</dt>
          <dd class="text-xl font-semibold">{{ summary.over }}</dd>
          <dd class="text-sm text-muted-foreground">
            {{
              summary.over === 1 && attention(summary.currency)
                ? t('reports.exceeded', { name: attention(summary.currency) })
                : t('reports.over', { over: summary.over, count: summary.count })
            }}
          </dd>
        </div>
      </dl>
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
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        <ul class="contents">
          <BudgetItem
            v-for="budget in section.items"
            :key="budget.id"
            :budget="budget"
            :salary="query.data.value?.period?.kind === 'salary'"
            @change="start(budget)"
            @remove="startDelete(budget)"
          />
        </ul>
        <UiButton
          v-if="section === sections.at(-1)"
          variant="outline"
          class="bg-transparent! h-full min-h-32 w-full rounded-xl border-dashed text-muted-foreground"
          @click="start(null)"
          ><Plus />{{ t('budgets.create') }}</UiButton
        >
      </div>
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
