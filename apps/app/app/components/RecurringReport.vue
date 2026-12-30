<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, Schemas } from '@cashflut/api-client'
import type { RecurringFilter } from '~/composables/useQueries'
const props = defineProps<{
  report: Schemas['RecurringReport']
  accounts: Account[]
  filter: RecurringFilter
}>()
const emit = defineEmits<{ edit: [item: Schemas['RecurringRow']] }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { schedule, money, day } = useFormat()
const notify = useNotify()
const categories = useCategories()
const route = useRoute()
const router = useRouter()
const suggestions = computed(() =>
  route.query.suggestions === 'income'
    ? props.report.groups
        .flatMap((g) => g.items)
        .filter((item) => item.currency === route.query.currency && item.estimate)
    : [],
)
const download = useRecurringDownload()
const { changeIncome } = useMutations()
const pending = ref<Schemas['RecurringRow']>()
const deleting = ref(false)
function askDelete(item: Schemas['RecurringRow']) {
  pending.value = item
  deleting.value = true
}
const fields = ['income', 'fixed', 'savings', 'remaining'] as const
const accountOptions = computed(() => [
  { value: '', label: t('recurring.all') },
  ...props.accounts.map((a) => ({ value: a.id, label: a.name })),
])
const categoryOptions = computed(() => [
  { value: '', label: t('recurring.all') },
  { value: 'unsorted', label: t('recurring.unsorted') },
  ...categories.items.value.map((c) => ({ value: c.id, label: categories.path(c) })),
])
const sortOptions = computed(() =>
  ['amount', 'name', 'next', 'category'].map((value) => ({ value, label: t(`recurring.sort.${value}`) })),
)
function select(key: string, value: string) {
  void router.replace({ query: { ...route.query, [key]: value || undefined } })
}
async function csv() {
  try {
    await download(props.filter)
  } catch (e) {
    notify.failure(e)
  }
}
async function change(action: 'delete' | 'dismiss' | 'restore', id: string) {
  try {
    await changeIncome.mutateAsync({ action, id })
    notify.success(t('recurring.saved'))
  } catch (e) {
    notify.failure(e)
  }
}
</script>
<template>
  <div class="flex flex-col gap-5">
    <section v-if="suggestions.length">
      <h2 class="font-semibold">{{ t('forecast.review') }} · {{ route.query.currency }}</h2>
      <UiButton v-for="item in suggestions" :key="item.id" variant="outline" @click="emit('edit', item)"
        >{{ item.name }} · {{ money(item.amount, item.currency) }}</UiButton
      >
    </section>
    <section v-for="total in report.totals" :key="total.currency" class="rounded-lg border bg-card p-4">
      <h2 class="font-semibold">{{ t('recurring.monthly') }}</h2>
      <dl class="mt-3 grid grid-cols-2 gap-3 sm:grid-cols-4">
        <div v-for="key in fields" :key="key" class="wrap-anywhere">
          <dt class="text-sm text-muted-foreground">{{ t(`recurring.total.${key}`) }}</dt>
          <dd class="font-semibold tabular-nums">{{ money(total[key], total.currency) }}</dd>
        </div>
      </dl>
    </section>
    <div class="grid gap-3 sm:grid-cols-2">
      <SelectField
        :model-value="filter.account_id ?? ''"
        :label="t('recurring.account')"
        :options="accountOptions"
        @update:model-value="select('account_id', $event)"
      />
      <SelectField
        :model-value="filter.category ?? ''"
        :label="t('recurring.sort.category')"
        :options="categoryOptions"
        @update:model-value="select('category', $event)"
      />
      <SelectField
        :model-value="filter.sort ?? 'amount'"
        :label="t('recurring.sortBy')"
        :options="sortOptions"
        @update:model-value="select('sort', $event)"
      />
      <SelectField
        :model-value="filter.order ?? 'asc'"
        :label="t('recurring.order')"
        :options="[
          { value: 'asc', label: t('recurring.asc') },
          { value: 'desc', label: t('recurring.desc') },
        ]"
        @update:model-value="select('order', $event)"
      />
    </div>
    <UiButton v-if="report.groups.length" variant="outline" class="self-start" @click="csv">{{
      t('recurring.csv')
    }}</UiButton>
    <p v-else-if="filter.account_id || filter.category">{{ t('recurring.none') }}</p>
    <section
      v-for="g in report.groups"
      :key="[g.direction, g.interval, g.interval_count, g.interval_unit, g.currency].join('-')"
    >
      <h2 class="font-semibold">
        {{ g.direction === 'income' ? t('recurring.total.income') : t('recurring.cost') }} · {{ schedule(g) }}
      </h2>
      <p>
        {{ money(g.amount, g.currency) }} ·
        {{ t('recurring.average', { amount: money(g.monthly, g.currency) }) }}
      </p>
      <ul class="mt-2 divide-y rounded-lg border">
        <li v-for="item in g.items" :key="item.id" class="flex flex-wrap justify-between gap-3 p-4">
          <div class="min-w-0 wrap-anywhere">
            <a v-if="g.direction === 'cost'" :href="`#contract-${item.id}`" class="font-semibold underline">{{
              item.name
            }}</a>
            <strong v-else>{{ item.name }}</strong>
            <NuxtLink
              v-if="!item.estimate && !item.person_id && !item.user_id"
              class="block underline"
              :to="localePath('/payments/' + item.id)"
              >{{ t('payments.history') }}</NuxtLink
            >
            <p>
              {{ item.account }} ·
              {{ item.category_id ? categories.name(item.category_id) : t('recurring.unsorted') }}
            </p>
            <p v-if="item.starts_on">{{ t('recurring.starts') }} · {{ day(item.starts_on) }}</p>
            <p v-if="item.ends_on">{{ t('recurring.ends') }} · {{ day(item.ends_on) }}</p>
            <p v-for="term in item.amount_changes" :key="term.effective_on">
              {{ day(term.effective_on) }} · {{ money(term.scoped_amount ?? term.amount, item.currency) }}
            </p>
            <p v-if="item.estimate">{{ t('overview.kind.estimate') }}</p>
            <p v-if="item.saving">{{ t('overview.kind.saving') }}</p>
          </div>
          <div class="tabular-nums">
            <SignedAmount :amount="item.amount" :currency="item.currency" :expense="g.direction === 'cost'" />
            · {{ day(item.next_due_on) }}
            <strong v-if="item.late">{{ t('people.late') }}</strong>
            <span v-if="item.outstanding && item.arrears" class="block">{{
              t('people.outstanding', {
                amount: money(item.outstanding, item.currency),
                arrears: money(item.arrears, item.currency),
              })
            }}</span>
            <p>{{ t('recurring.average', { amount: money(item.monthly, item.currency) }) }}</p>
          </div>
          <div v-if="g.direction === 'income'" class="flex w-full flex-wrap gap-2">
            <UiButton variant="outline" @click="emit('edit', item)">{{
              item.estimate ? t('recurring.confirm') : t('recurring.edit')
            }}</UiButton>
            <UiButton v-if="item.estimate" variant="ghost" @click="change('dismiss', item.id)">{{
              t('recurring.dismiss')
            }}</UiButton>
            <UiButton v-else variant="ghost" @click="askDelete(item)">{{ t('recurring.remove') }}</UiButton>
          </div>
        </li>
      </ul>
    </section>
    <div v-for="item in report.dismissed" :key="item.id" class="flex flex-wrap items-center gap-3">
      <span
        >{{ item.counterparty_name || item.counterparty_iban }} ·
        <SignedAmount :amount="item.amount" :currency="item.currency" /></span
      ><UiButton variant="outline" @click="change('restore', item.id)">{{ t('recurring.restore') }}</UiButton>
    </div>
    <ConfirmDialog
      v-model:open="deleting"
      :title="t('recurring.remove')"
      :description="t('recurring.warning', { name: pending?.name ?? '' })"
      :confirm-label="t('recurring.remove')"
      @confirm="pending && change('delete', pending.id)"
    />
  </div>
</template>
