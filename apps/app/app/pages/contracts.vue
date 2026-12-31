<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from '#ui/components/ui/dropdown-menu'
import { product } from '../../shared/product'

import type { PaymentRow } from '~/utils/recurring'
import type { RecurringFilter } from '~/composables/useQueries'
import type { Schemas, Contract, ContractRejection, ContractSuggestion } from '@cashflut/api-client'

const { t, locale } = useI18n()

const route = useRoute()
const router = useRouter()
const notify = useNotify()
const session = useSessionStore()
const { schedule, money, day, percent } = useFormat()
const { deleteContract, rejectSuggestion, restoreSuggestion } = useMutations()
useHead({ title: () => t('contracts.title') })

// The view is in the address. Without a household there is only the own one.
const view = computed({
  get: () => (session.household && route.query.view === 'household' ? 'household' : 'person'),
  set: (value: string) =>
    void router.replace({ query: { ...route.query, view: value === 'household' ? 'household' : undefined } }),
})
const views = computed(() => [
  { value: 'person', label: t('contracts.view.person') },
  { value: 'household', label: t('counting.home') },
])

const filter = computed<RecurringFilter>(() => ({
  view: view.value,
  account_id: typeof route.query.account_id === 'string' ? route.query.account_id : undefined,
  category: typeof route.query.category === 'string' ? route.query.category : undefined,
  layout: 'page',
  direction:
    route.query.direction === 'income' || route.query.direction === 'cost'
      ? route.query.direction
      : undefined,
  sort:
    route.query.sort === 'name' || route.query.sort === 'category' || route.query.sort === 'amount'
      ? route.query.sort
      : 'next',
  order: route.query.order === 'desc' ? 'desc' : 'asc',
}))
const recurring = useRecurringQuery(filter)
const incomeOpen = ref(false)
const income = ref<Schemas['RecurringRow'] | null>(null)
function editIncome(item: Schemas['RecurringRow'] | null) {
  income.value = item
  incomeOpen.value = true
}
const counting = useHouseholdCounting()
const paymentsOnly = computed(() => view.value === 'person' && counting.data.value?.mode === 'contributions')
const contracts = useContractsQuery()
const suggestions = useContractSuggestionsQuery()
const rejections = useContractRejectionsQuery()
const summary = useContractSummaryQuery(view)
const accountsQuery = useAccountsQuery()
const accounts = computed(() => accountsQuery.data.value?.items ?? [])
const accountName = (id: string) => accounts.value.find((account) => account.id === id)?.name ?? ''

const destinations = computed(
  () =>
    new Set(
      accounts.value.flatMap((a) =>
        a.space.kind === 'household' && a.enabled !== false && a.iban ? [normalizeIban(a.iban)] : [],
      ),
    ),
)
function inView<T extends { space_id: string; counterparty_iban?: string }>(items: T[] | undefined): T[] {
  return (items ?? []).filter((item) => {
    const shared = item.space_id === session.household?.id
    if (view.value === 'household') return shared
    if (paymentsOnly.value) return !shared
    return shared || !item.counterparty_iban || !destinations.value.has(normalizeIban(item.counterparty_iban))
  })
}
const narrow = window.matchMedia('(width < 48rem)')
const compact = ref(narrow.matches)
function resize() {
  compact.value = narrow.matches
}
narrow.addEventListener('change', resize)
onUnmounted(() => narrow.removeEventListener('change', resize))

const categories = useCategories()
const download = useRecurringDownload()
const { changeIncome } = useMutations()
const pending = ref<Schemas['RecurringRow']>()
const deletingIncome = ref(false)
const filtered = computed(
  () => !!(filter.value.account_id || filter.value.category || filter.value.direction),
)
function categoryName(id: string) {
  const category = categories.items.value.find((item) => item.id === id)
  return category?.name ?? category?.key ?? ''
}
const rows = computed(() =>
  recurring.data.value
    ? paymentRows(
        recurring.data.value,
        (contracts.data.value?.items ?? []).filter((c) => !c.ended || inView([c]).length > 0),
        filter.value,
        accountName,
        categoryName,
      )
    : [],
)
const ended = computed(() => rows.value.filter((row) => row.contract?.ended))
const endedList = useTemplateRef<HTMLDetailsElement>('endedList')
watchEffect(() => {
  if (endedList.value && ended.value.some((row) => row.id === route.query.payment))
    endedList.value.open = true
})
const householdInfo = useHouseholdQuery()
const optionsOpen = ref<boolean>()
watch(view, () => {
  optionsOpen.value = undefined
})
const showOptions = computed(
  () => optionsOpen.value ?? (!!route.query.suggestions || !!route.query.sort || filtered.value),
)
function visibleRows(items: PaymentRow[], key: string) {
  if (key !== 'receipts' && key !== 'payments') return items
  const byParty = new Map<string, PaymentRow[]>()
  for (const row of items) {
    const id =
      row.interval !== 'monthly'
        ? row.id
        : (row.household_destination_id ?? row.user_id ?? row.person_id ?? row.id) + row.currency
    const list = byParty.get(id) ?? []
    list.push(row)
    byParty.set(id, list)
  }
  return [...byParty.values()].map((parts) => {
    if (key === 'payments' && parts.length === 1) return parts[0]!
    const first = parts.find((r) => r.id === route.query.payment) ?? parts[0]!
    const data = householdInfo.data.value
    const participant = first.user_id
      ? data?.members.find((m) => m.user_id === first.user_id)
      : data?.people?.find((p) => p.id === first.person_id)
    return {
      ...first,
      parts,
      name: key === 'payments' ? first.name : participant?.name || first.name,
      account: new Intl.ListFormat(locale.value).format([...new Set(parts.map((r) => r.account))]),
      amount: reportSum(...parts.map((r) => r.amount)),
      monthly: reportSum(...parts.map((r) => r.monthly)),
    }
  })
}
const sections = computed(() => {
  const household = view.value === 'household'
  const groups = [
    { key: 'payments', title: t('counting.transfers') },
    { key: 'shared', title: t('counting.part') },
    {
      key: 'cost',
      title: household ? t('counting.contracts') : t('counting.own'),
    },
    { key: 'receipts', title: t('counting.receipts') },
    { key: 'income', title: t('recurring.total.income') },
  ]
  return groups.flatMap(({ key, title }) => {
    const items = rows.value.filter((row) => {
      if (row.contract?.ended) return false
      if (row.household_destination_id || row.user_id || row.person_id)
        return key === (row.direction === 'cost' ? 'payments' : 'receipts')
      if (!household && row.contract && row.contract.space_id === session.household?.id)
        return key === 'shared'
      return row.direction === key
    })
    if (!items.length) return []
    const valued = items.flatMap((r) =>
      r.monthly_eur ? [r.monthly_eur] : r.currency === 'EUR' && r.monthly ? [r.monthly] : [],
    )
    const totals = valued.length ? [{ currency: 'EUR', amount: reportSum(...valued) }] : []
    return [{ key, title, items: visibleRows(items, key), totals }]
  })
})
const offered = computed(() => {
  const costs =
    filter.value.direction === 'income'
      ? []
      : inView(suggestions.data.value?.items).filter((item) => matchesRecurring(item, filter.value))
  const estimates = (recurring.data.value?.rows ?? []).filter((row) => row.estimate)
  if (route.query.suggestions === 'income')
    estimates.sort(
      (a, b) => Number(b.currency === route.query.currency) - Number(a.currency === route.query.currency),
    )
  return [...estimates, ...costs]
})
const rejected = computed(() =>
  filter.value.direction === 'income'
    ? []
    : inView(rejections.data.value?.items).filter((item) => matchesRecurring(item, filter.value)),
)
const fields = ['income', 'fixed', 'savings', 'remaining'] as const
const accountOptions = computed(() => [
  { value: '', label: t('recurring.all') },
  ...accounts.value.map((a) => ({ value: a.id, label: a.name })),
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
    await download(filter.value)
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
const totals = computed(() => summary.data.value?.totals ?? [])

const queries = computed(() => [
  contracts,
  suggestions,
  rejections,
  summary,
  recurring,
  accountsQuery,
  ...(session.household ? [view.value === 'person' ? counting : householdInfo] : []),
])
const status = computed(() => {
  if (queries.value.some((query) => query.status.value === 'pending')) return 'loading'
  if (session.household && view.value === 'person' && counting.status.value === 'error') return 'error'
  const failed = queries.value.some((query) => query.status.value === 'error')
  return pickViewStatus(
    failed ? 'error' : 'success',
    (recurring.data.value?.groups.length ?? 0) +
      (recurring.data.value?.dismissed.length ?? 0) +
      (filtered.value ? 1 : 0) +
      rows.value.length +
      offered.value.length +
      rejected.value.length,
  )
})
const error = computed(() => queries.value.map((query) => query.error.value).find(Boolean))
function retry() {
  for (const query of queries.value) void query.refetch()
}

watchEffect(() => {
  if (
    route.query.payment &&
    !queries.value.some((q) => q.status.value !== 'success') &&
    !rows.value.some((row) => row.id === route.query.payment)
  )
    select('payment', '')
})
function removeRow(item: PaymentRow) {
  if (item.contract) askDelete(item.contract)
  else {
    pending.value = item
    deletingIncome.value = true
  }
}
const editOpen = ref(false)
const editing = ref<Contract | null>(null)
const confirming = ref<ContractSuggestion | null>(null)
function edit(contract: Contract | null, suggestion: ContractSuggestion | null = null) {
  editing.value = contract
  confirming.value = suggestion
  editOpen.value = true
}

const rejectOpen = ref(false)
const rejecting = ref<ContractSuggestion | null>(null)
function askReject(suggestion: ContractSuggestion) {
  rejecting.value = suggestion
  rejectOpen.value = true
}
async function reject() {
  if (!rejecting.value) return
  try {
    await rejectSuggestion.mutateAsync(rejecting.value.id)
    notify.success(t('contracts.suggestions.rejected'))
  } catch (failure) {
    notify.failure(failure)
  }
}

const deleteOpen = ref(false)
const deleting = ref<Contract | null>(null)
const deleteWarning = useDocumentWarning(() =>
  deleteOpen.value && deleting.value ? { contract_id: deleting.value.id } : null,
)
function askDelete(contract: Contract) {
  deleting.value = contract
  deleteOpen.value = true
}
async function remove() {
  if (!deleting.value) return
  try {
    await deleteContract.mutateAsync(deleting.value.id)
    notify.success(t('contracts.delete.done'))
  } catch (failure) {
    notify.failure(failure)
  }
}

// Without a file store the app offers no documents.
const storage = useFileStorageQuery()
const keepsFiles = computed(() => {
  const state = storage.data.value?.state
  return state !== undefined && state !== 'not_configured'
})
const documentsOpen = ref(false)
const documented = ref<Contract | null>(null)
function showDocuments(contract: Contract) {
  documented.value = contract
  documentsOpen.value = true
}

async function restore(rejection: ContractRejection) {
  try {
    await restoreSuggestion.mutateAsync(rejection.id)
    notify.success(t('contracts.rejected.restored'))
  } catch (failure) {
    notify.failure(failure)
  }
}

const partyName = (item: { counterparty_name: string; counterparty_iban: string }) =>
  item.counterparty_name || item.counterparty_iban
</script>

<template>
  <ViewFrame
    :title="t('contracts.title')"
    :description="t('contracts.description')"
    :status="status"
    :error="error"
    :empty-title="t('contracts.empty.title')"
    :empty-text="t('contracts.empty.text', { product })"
    @retry="retry"
  >
    <template #actions>
      <DropdownMenu>
        <DropdownMenuTrigger as-child
          ><UiButton>{{ t('recurring.addEntry') }}</UiButton></DropdownMenuTrigger
        >
        <DropdownMenuContent align="end">
          <DropdownMenuItem @select="editIncome(null)">{{ t('recurring.add') }}</DropdownMenuItem>
          <DropdownMenuItem @select="edit(null)">{{ t('contracts.add') }}</DropdownMenuItem>
          <DropdownMenuItem @select="optionsOpen = !showOptions">{{
            t('counting.options')
          }}</DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </template>
    <template v-if="session.household" #filters>
      <div
        role="group"
        :aria-label="t('contracts.view.label')"
        class="inline-flex w-fit gap-1 rounded-lg bg-muted p-1"
      >
        <UiButton
          v-for="option in views"
          :key="option.value"
          :variant="view === option.value ? 'secondary' : 'ghost'"
          :aria-pressed="view === option.value"
          @click="view = option.value"
          >{{ option.label }}</UiButton
        >
      </div>
    </template>
    <p
      v-if="recurring.data.value?.missing_rate || summary.data.value?.missing_rate"
      class="text-sm text-muted-foreground"
    >
      {{ t('rates.incomplete') }}
    </p>
    <section
      v-for="total in recurring.data.value?.confirmed"
      :key="total.currency"
      :aria-label="t('recurring.monthly')"
    >
      <CustomFigureStrip
        :figures="
          fields.map((key) => ({
            label: t(
              {
                income: view === 'household' ? 'counting.monthlyReceipts' : 'counting.income',
                fixed: 'recurring.total.fixed',
                savings: 'recurring.total.savings',
                remaining: view === 'household' ? 'counting.rest' : 'recurring.total.remaining',
              }[key],
            ),
            value: money(total[key], total.currency),
            tone: key === 'income' ? ('income' as const) : undefined,
          }))
        "
      />
    </section>
    <div v-show="showOptions">
      <div class="grid gap-4 py-4">
        <details v-if="totals.length">
          <summary>{{ t('contracts.sums.title') }} · {{ t('recurring.wholeView') }}</summary>
          <section :aria-label="t('contracts.sums.title')">
            <div v-for="total in totals" :key="total.currency" class="rounded-lg border bg-card p-4">
              <dl class="grid gap-3 sm:grid-cols-2 @5xl/page-frame:grid-cols-4">
                <div>
                  <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.fixedPerMonth') }}</dt>
                  <dd class="text-lg font-semibold tabular-nums">
                    {{ money(total.fixed_per_month, total.currency) }}
                  </dd>
                </div>
                <div>
                  <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.fixedPerYear') }}</dt>
                  <dd class="text-lg font-semibold tabular-nums">
                    {{ money(total.fixed_per_year, total.currency) }}
                  </dd>
                </div>
                <template v-if="/[1-9]/.test(total.saving_per_year)">
                  <div>
                    <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.savingPerMonth') }}</dt>
                    <dd class="tabular-nums">{{ money(total.saving_per_month, total.currency) }}</dd>
                  </div>
                  <div>
                    <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.savingPerYear') }}</dt>
                    <dd class="tabular-nums">{{ money(total.saving_per_year, total.currency) }}</dd>
                  </div>
                </template>
                <div>
                  <dt class="text-sm text-muted-foreground">{{ t('contracts.sums.expected') }}</dt>
                  <dd class="tabular-nums">{{ money(total.expected, total.currency) }}</dd>
                </div>
              </dl>
            </div>
          </section>
        </details>
        <section
          v-if="offered.length > 0"
          :aria-label="t('contracts.suggestions.title')"
          class="flex flex-col gap-3"
        >
          <h2 class="font-semibold">{{ t('contracts.suggestions.title') }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('contracts.suggestions.text') }}</p>
          <ul class="divide-y rounded-lg border bg-card">
            <li
              v-for="item in offered"
              :key="item.id"
              class="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-3 p-3 sm:grid-cols-[auto_minmax(0,1fr)_auto]"
            >
              <CustomMark :color-key="item.id" :initials="item.name.slice(0, 2).toUpperCase()" />
              <div class="flex min-w-0 flex-1 flex-col gap-1">
                <h3 class="font-medium break-words">{{ item.name }}</h3>
                <p class="text-sm tabular-nums">
                  <SignedAmount
                    :amount="item.amount"
                    :currency="item.currency"
                    :expense="!('estimate' in item)"
                  />
                  ·
                  {{ schedule(item) }}
                </p>
                <p class="text-sm text-muted-foreground">
                  <template v-if="item.charges"
                    >{{ t('recurring.matches', { count: item.charges }) }} ·
                  </template>
                  <template v-if="'last_charge_on' in item"
                    >{{ t('contracts.lastCharge', { date: day(item.last_charge_on) }) }} ·
                  </template>
                  <template v-else-if="item.last_booking_on"
                    >{{ t('contracts.lastCharge', { date: day(item.last_booking_on) }) }} ·
                  </template>
                  {{ accountName(item.account_id) }}
                </p>
                <div
                  v-if="('unconfirmed' in item && item.unconfirmed) || item.saving"
                  class="flex flex-wrap gap-2"
                >
                  <UiBadge v-if="'unconfirmed' in item && item.unconfirmed" variant="outline">
                    {{ t('contracts.suggestions.unconfirmed') }}
                  </UiBadge>
                  <UiBadge v-if="item.saving" variant="secondary">{{ t('contracts.saving') }}</UiBadge>
                </div>
              </div>
              <div class="col-span-full flex flex-wrap gap-2 sm:col-span-1">
                <UiButton
                  size="sm"
                  class="max-md:h-11"
                  @click="'estimate' in item ? editIncome(item) : edit(null, item)"
                >
                  {{ t('contracts.suggestions.confirm') }}
                  <span class="sr-only">{{ item.name }}</span>
                </UiButton>
                <UiButton
                  variant="outline"
                  size="sm"
                  class="max-md:h-11"
                  @click="'estimate' in item ? change('dismiss', item.id) : askReject(item)"
                >
                  {{ t('recurring.dismiss') }}
                  <span class="sr-only">{{ item.name }}</span>
                </UiButton>
              </div>
            </li>
          </ul>
        </section>

        <div
          v-for="item in recurring.data.value?.dismissed"
          :key="item.id"
          class="flex flex-wrap items-center gap-3"
        >
          <span
            >{{ item.counterparty_name || item.counterparty_iban }} ·
            <SignedAmount :amount="item.amount" :currency="item.currency" /></span
          ><UiButton variant="outline" @click="change('restore', item.id)">{{
            t('recurring.restore')
          }}</UiButton>
        </div>
        <section
          v-if="rejected.length > 0"
          :aria-label="t('contracts.rejected.title')"
          class="flex flex-col gap-3"
        >
          <h2 class="font-semibold">{{ t('contracts.rejected.title') }}</h2>
          <ul class="divide-y rounded-lg border bg-card">
            <li
              v-for="item in rejected"
              :key="item.id"
              class="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div class="min-w-0 text-sm">
                <p class="break-words">{{ partyName(item) }}</p>
                <p class="text-muted-foreground tabular-nums">
                  <SignedAmount :amount="item.amount" :currency="item.currency" expense /> ·
                  {{ schedule(item) }}
                  ·
                  {{ accountName(item.account_id) }}
                </p>
              </div>
              <UiButton variant="ghost" size="sm" class="max-md:h-11" @click="restore(item)">
                {{ t('contracts.rejected.restore') }}
                <span class="sr-only">{{ partyName(item) }}</span>
              </UiButton>
            </li>
          </ul>
        </section>

        <div
          class="grid min-w-0 items-end gap-3 sm:grid-cols-2 xl:grid-cols-[auto_repeat(3,minmax(0,1fr))_auto]"
        >
          <div class="flex flex-wrap gap-1">
            <UiButton
              v-for="value in ['', 'cost', 'income']"
              :key="value"
              :aria-pressed="(filter.direction ?? '') === value"
              :variant="(filter.direction ?? '') === value ? 'default' : 'outline'"
              @click="select('direction', value)"
              >{{
                value === 'cost'
                  ? t('recurring.cost')
                  : value
                    ? t('recurring.total.income')
                    : t('recurring.all')
              }}</UiButton
            >
          </div>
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
            :model-value="filter.sort ?? 'next'"
            :label="t('recurring.sortBy')"
            :options="sortOptions"
            @update:model-value="select('sort', $event)"
          />

          <CustomListMenu
            :label="t('recurring.options')"
            :selection="{ order: filter.order ?? 'asc' }"
            :groups="[
              {
                key: 'order',
                label: t('recurring.order'),
                options: [
                  { value: 'asc', label: t('recurring.asc') },
                  { value: 'desc', label: t('recurring.desc') },
                ],
              },
              {
                key: 'export',
                label: t('recurring.export'),
                options: [{ value: 'csv', label: t('recurring.csv') }],
              },
            ]"
            @select="(key, value) => (key === 'export' ? csv() : select(key, value))"
          />
        </div>
      </div>
    </div>
    <p v-if="filtered && !rows.length && !offered.length">{{ t('recurring.none') }}</p>
    <section
      v-for="section in sections"
      :key="section.key"
      :aria-label="section.key === 'cost' ? t('contracts.list.title') : section.title"
    >
      <div class="mb-2 flex items-center justify-between gap-2 max-md:text-sm">
        <h2 class="font-semibold">{{ section.title }}</h2>
        <span
          v-for="total in section.totals"
          :key="total.currency"
          class="shrink-0 font-semibold max-md:max-w-28"
          >{{ t('recurring.average', { amount: money(total.amount, total.currency) }) }}</span
        >
      </div>
      <CustomDetailList
        ><RecurringRow
          v-for="item in section.items"
          :key="item.id"
          :item="item"
          :share="
            section.key === 'shared'
              ? percent(accounts.find((a) => a.id === item.account_id)?.my_share_percent ?? '0')
              : undefined
          "
          :compact="compact"
          :documents="keepsFiles"
          @edit="$event.contract ? edit($event.contract) : editIncome($event)"
          @files="$event.contract && showDocuments($event.contract)"
          @remove="removeRow($event)"
      /></CustomDetailList>
    </section>
    <details v-if="ended.length" ref="endedList">
      <summary>{{ t('contracts.ended.title') }} ({{ ended.length }})</summary>
      <section :aria-label="t('contracts.ended.title')">
        <CustomDetailList
          ><RecurringRow
            v-for="item in ended"
            :key="item.id"
            :item="item"
            :compact="compact"
            :documents="keepsFiles"
            @edit="$event.contract ? edit($event.contract) : editIncome($event)"
            @files="$event.contract && showDocuments($event.contract)"
            @remove="removeRow($event)"
        /></CustomDetailList>
      </section>
    </details>
    <template #dialogs>
      <ConfirmDialog
        v-model:open="deletingIncome"
        :title="t('recurring.remove')"
        :description="t('recurring.warning', { name: pending?.name ?? '' })"
        :confirm-label="t('recurring.remove')"
        @confirm="pending && change('delete', pending.id)"
      />

      <ContractDialog
        v-model:open="incomeOpen"
        :accounts="accounts"
        :income="income"
        :contract="null"
        :suggestion="null"
      />
      <ContractDialog
        v-model:open="editOpen"
        :accounts="accounts"
        :contract="editing"
        :suggestion="confirming"
      />
      <ContractDocumentsDialog v-model:open="documentsOpen" :contract="documented" />
      <ConfirmDialog
        v-model:open="rejectOpen"
        :title="t('contracts.suggestions.rejectTitle', { name: rejecting?.name ?? '' })"
        :description="t('contracts.suggestions.rejectText', { product })"
        :confirm-label="t('contracts.suggestions.reject')"
        @confirm="reject"
      />
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('contracts.delete.title', { name: deleting?.name ?? '' })"
        :description="t('contracts.delete.text', { product })"
        :confirm-label="t('contracts.delete.action')"
        :note="deleteWarning.note.value"
        :blocked="deleteWarning.blocked.value"
        @confirm="remove"
      />
    </template>
  </ViewFrame>
</template>
