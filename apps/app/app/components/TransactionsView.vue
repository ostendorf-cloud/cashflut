<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Search, ListFilter } from '@lucide/vue'
import type { Transaction } from '@cashflut/api-client'
import { skipReasonKey, type SelectionReport } from '~/utils/project'

const props = defineProps<{ behindPanel?: boolean }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const session = useSessionStore()
if (!props.behindPanel) useHead({ title: () => t('transactions.title') })

// The filters live in the address, so a reload and a shared link show the same list.
const filters = computed(() => {
  const saved = session.returnRow
  return parseFilters(
    props.behindPanel && saved?.detail === route.path ? router.resolve(saved.from).query : route.query,
  )
})
const expanded = ref(!!(filters.value.space_id || filters.value.category_id || filters.value.unsorted))
function change(part: Partial<TransactionFilters>) {
  void router.replace({ query: filterQuery({ ...filters.value, ...part }) })
}
const field = (name: keyof TransactionFilters) =>
  computed({ get: () => filters.value[name], set: (value: string) => change({ [name]: value }) })
const account = field('account_id')
const from = field('from')
const to = field('to')

// The search waits until the person pauses.
const search = ref(filters.value.q)
let timer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  clearTimeout(timer)
  if (value !== filters.value.q) timer = setTimeout(() => change({ q: value }), 300)
})
watch(
  () => filters.value.q,
  (value) => (search.value = value),
)
onUnmounted(() => clearTimeout(timer))

const transactions = useTransactionsQuery(filters)
const accounts = useAccountsQuery()
const rows = computed(() => transactions.data.value?.pages.flatMap((page) => page.items) ?? [])
const total = computed(() => rows.value[0]?.filtered_count)
const pending = usePendingQuery(filters)
// Pending entries have no category, so a filter by category leaves them out.
const byCategory = computed(() => !!(filters.value.category_id || filters.value.unsorted))
const pendingRows = computed(() => (byCategory.value ? [] : (pending.data.value?.items ?? [])))
const pendingFailed = computed(() => !byCategory.value && !!pending.error.value)
const status = computed(() =>
  pickTransactionsStatus(
    { status: transactions.status.value, count: rows.value.length },
    { status: pending.status.value, count: pendingRows.value.length },
  ),
)
const hasPending = computed(() => pendingRows.value.length > 0 || pendingFailed.value)
function retry() {
  void transactions.refetch()
  void pending.refetch()
}
const filtered = computed(() => isFiltered(filters.value))

const accountOptions = computed(() => [
  { value: '', label: t('transactions.filter.allAccounts') },
  ...(accounts.data.value?.items ?? []).map((item) => ({ value: item.id, label: item.name })),
])
const spaceOptions = computed(() => [
  { value: '', label: t('transactions.filter.allSpaces') },
  { value: session.me?.personal_space_id ?? '', label: t('accounts.personal') },
  // A household has the id of its space.
  ...(session.me?.household ? [{ value: session.me.household.id, label: session.me.household.name }] : []),
])

const { items: categories, inSpace, label, path } = useCategories()
const review = useCategoryReviewQuery()
const { acknowledgeReview } = useMutations()
const notify = useNotify()
const active = ref<string[]>([])
const affected = computed(() => {
  const ids = active.value.length ? active.value : (review.data.value?.category_ids ?? [])
  return categories.value.filter((c) => ids.includes(c.id))
})
async function acknowledge(start: boolean) {
  const ids = review.data.value?.category_ids ?? []
  try {
    await acknowledgeReview.mutateAsync()
    if (start) active.value = ids
  } catch (error) {
    notify.failure(error)
  }
}
function reviewCategory(space_id: string, category_id: string) {
  clearTimeout(timer)
  search.value = ''
  void router.replace({ query: { space_id, category_id } })
}
// A category belongs to one area, so its filter does not survive a change to another one.
const space = computed({
  get: () => filters.value.space_id,
  set: (value: string) => {
    const chosen = categories.value.find((item) => item.id === filters.value.category_id)
    const elsewhere = value !== '' && chosen !== undefined && chosen.space_id !== value
    change(elsewhere ? { space_id: value, category_id: '' } : { space_id: value })
  },
})
const correcting = ref<Transaction | null>(null)
const category = computed({
  get: () => (filters.value.unsorted ? 'unsorted' : filters.value.category_id),
  set: (value: string) =>
    change(
      value === 'unsorted' ? { unsorted: 'true', category_id: '' } : { unsorted: '', category_id: value },
    ),
})
// With a household, two spaces have categories of the same name, so each one names its space.
const categoryChoices = computed(() => {
  const spaces = spaceOptions.value.filter((option) => option.value !== '')
  const shown = spaces.filter((option) => !filters.value.space_id || option.value === filters.value.space_id)
  return [
    { value: '', label: t('transactions.filter.allCategories') },
    { value: 'unsorted', label: t('category.unsorted') },
    ...shown.flatMap((space) =>
      categoryOptions(inSpace(space.value), label).map((option) => ({
        value: option.value,
        label: session.me?.household ? `${space.label}: ${option.label}` : option.label,
      })),
    ),
  ]
})

const { monthName } = useFormat()
const current = new Date().toISOString().slice(0, 7)
function lastDay(month: string) {
  return new Date(Date.parse(addMonths(month, 1) + '-01') - 86400000).toISOString().slice(0, 10)
}
const month = computed({
  get() {
    if (!from.value && !to.value) return ''
    const value = from.value.slice(0, 7)
    return from.value.endsWith('-01') && lastDay(value) === to.value ? value : 'range'
  },
  set(value: string) {
    if (value === 'range') {
      expanded.value = true
      return
    }
    change({ from: value ? value + '-01' : '', to: value ? lastDay(value) : '' })
  },
})
const periods = computed(() => [
  { value: '', label: t('transactions.filter.allMonths') },
  ...Array.from(
    new Set([
      ...Array.from({ length: 8 }, (_, i) => addMonths(current, -i)),
      ...(month.value && month.value !== 'range' ? [month.value] : []),
    ]),
  ).map((value) => ({ value, label: monthName(value) })),
  { value: 'range', label: t('transactions.filter.range') },
])

// Several rows at once go into a project or out of one. Only rows that are shown stay selected.
const selecting = ref(false)
const projects = useProjectsQuery()
const selectable = computed(() => (projects.data.value?.items ?? []).some((item) => item.closed_at === null))
const selected = ref<string[]>([])
const selection = computed(() => rows.value.filter((row) => selected.value.includes(row.id)))
const allSelected = computed(() => rows.value.length > 0 && selection.value.length === rows.value.length)
function toggleSelection() {
  selecting.value = !selecting.value
  selectAll(false)
  expanded.value = false
}
function selectAll(on: boolean) {
  selected.value = on ? rows.value.map((row) => row.id) : []
}
const action = ref<'add' | 'remove'>('add')
const selectionOpen = ref(false)
function startSelection(chosen: 'add' | 'remove') {
  action.value = chosen
  selectionOpen.value = true
}
const reports = ref<SelectionReport[]>([])
function finished(stored: SelectionReport[]) {
  reports.value = stored
  selected.value = []
}
// A report ends the selection, and the button that opened the dialog is gone with it.
function focusAfterSelection(event: Event) {
  if (selection.value.length > 0) return
  event.preventDefault()
  const target = document.querySelector<HTMLElement>('#main [data-select-all]')
  ;(target ?? document.querySelector<HTMLElement>('#main h1'))?.focus()
}
watch(
  () => JSON.stringify(filters.value),
  () => {
    selected.value = []
    reports.value = []
  },
)

function reset() {
  search.value = ''
  void router.replace({ query: {} })
}
const repayment = computed(() =>
  route.query.repayment === 'list' ? 'list' : parseFilters({ account_id: route.query.repayment }).account_id,
)
const heading = ref<HTMLElement>()
function showRepayment(id: string) {
  void router.push({ query: { ...route.query, repayment: id || undefined } })
}
watch(repayment, async () => {
  await nextTick()
  heading.value?.focus()
})

onBeforeRouteLeave((to, from) => {
  if (props.behindPanel) return
  const id = to.params.id
  if (typeof id === 'string' && to.path.startsWith(localePath('/transactions') + '/')) {
    session.returnRow = {
      from: from.fullPath,
      detail: to.path,
      id,
      top: window.scrollY,
      pages: transactions.data.value?.pages.length ?? 1,
    }
  } else session.returnRow = undefined
})
onMounted(async () => {
  if (props.behindPanel) return
  const saved = session.returnRow
  if (!saved || saved.from !== route.fullPath) return
  session.returnRow = undefined
  if (!transactions.data.value) await transactions.refresh()
  for (
    let page = transactions.data.value?.pages.length ?? 0;
    page < saved.pages && transactions.hasNextPage.value;
    page++
  ) {
    await transactions.loadNextPage()
  }
  await nextTick()
  requestAnimationFrame(() => {
    if (route.fullPath !== saved.from) return
    document
      .querySelector<HTMLElement>(`[data-booking="${CSS.escape(saved.id)}"]`)
      ?.focus({ preventScroll: true })
    window.scrollTo(0, saved.top)
  })
})
</script>

<template>
  <ViewFrame
    :title="t('transactions.title')"
    :description="total === undefined ? undefined : t('transactions.matching', total)"
    :status="status"
    :error="transactions.error.value"
    :empty-title="filtered ? t('transactions.empty.filtered.title') : t('transactions.empty.none.title')"
    :empty-text="filtered ? t('transactions.empty.filtered.text') : t('transactions.empty.none.text')"
    @retry="retry"
  >
    <template #actions>
      <SortingLink />
    </template>
    <template #banner>
      <section v-if="repayment" class="grid min-w-0 gap-4 rounded-lg border p-4">
        <div class="flex max-w-[45rem] flex-wrap items-center justify-between gap-2">
          <h2 ref="heading" tabindex="-1" class="font-semibold">{{ t('repayment.title') }}</h2>
          <UiButton variant="ghost" @click="showRepayment('')">{{ t('dialog.close') }}</UiButton>
        </div>
        <RepaymentList v-if="repayment === 'list'" @show="showRepayment" />
        <RepaymentBooking v-else :id="repayment" :key="repayment" @show="showRepayment" />
      </section>
      <UiAlert v-if="review.error.value && !active.length" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('categoryReview.failed') }}</p>
          <UiButton variant="outline" class="mt-3 max-md:h-11" @click="review.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <section v-else-if="affected.length" class="grid gap-3 rounded-lg border p-4">
        <h2 class="font-semibold">{{ t('categoryReview.title') }}</h2>
        <p>{{ t('categoryReview.text') }}</p>
        <div class="flex flex-wrap gap-2">
          <template v-if="active.length">
            <UiButton
              v-for="item in affected"
              :key="item.id"
              variant="outline"
              class="h-auto min-h-11 whitespace-normal break-all"
              @click="reviewCategory(item.space_id, item.id)"
            >
              {{
                t('categoryReview.link', {
                  space: spaceOptions.find((s) => s.value === item.space_id)?.label,
                  category: path(item),
                })
              }}
            </UiButton>
            <UiButton class="max-md:h-11" @click="active = []">{{ t('categoryReview.finish') }}</UiButton>
          </template>
          <template v-else>
            <UiButton
              class="max-md:h-11"
              :disabled="acknowledgeReview.isLoading.value"
              @click="acknowledge(true)"
              >{{ t('categoryReview.start') }}</UiButton
            >
            <UiButton
              variant="outline"
              class="max-md:h-11"
              :disabled="acknowledgeReview.isLoading.value"
              @click="acknowledge(false)"
              >{{ t('categoryReview.dismiss') }}</UiButton
            >
          </template>
        </div>
      </section>
    </template>
    <template #filters>
      <form
        role="search"
        :aria-label="t('transactions.filter.label')"
        class="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-end gap-2 lg:justify-start lg:grid-cols-[minmax(12rem,520px)_minmax(8rem,10rem)_10rem_max-content]"
        @submit.prevent="change({ q: search })"
      >
        <label class="relative min-w-0 max-lg:col-span-full"
          ><Search
            aria-hidden="true"
            class="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" /><UiInput
            v-model="search"
            class="pl-9 max-md:h-11"
            type="search"
            :aria-label="t('transactions.filter.search')"
            :placeholder="t('transactions.filter.search')"
            :maxlength="200"
        /></label>
        <SelectField
          v-model="account"
          class="min-w-0 [&_label]:sr-only max-lg:[&_select]:pl-2"
          :label="t('transactions.filter.account')"
          :options="accountOptions"
        />
        <SelectField
          v-model="month"
          class="min-w-0 [&_label]:sr-only max-lg:[&_select]:pl-2"
          :label="t('statistics.filter.month')"
          :options="periods"
        />
        <UiButton
          type="button"
          class="max-md:h-11 max-lg:has-[>svg]:px-2"
          variant="outline"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
          ><ListFilter aria-hidden="true" class="max-lg:hidden" />{{ t('nav.filters') }}</UiButton
        >
        <template v-if="expanded">
          <div class="col-span-full grid min-w-0 gap-3 sm:grid-cols-2 lg:grid-cols-4 [contain:inline-size]">
            <TextField v-model="from" type="date" :label="t('transactions.filter.from')" />
            <TextField v-model="to" type="date" :label="t('transactions.filter.to')" />
            <SelectField v-model="space" :label="t('transactions.filter.space')" :options="spaceOptions" />
            <SelectField
              v-model="category"
              :label="t('transactions.filter.category')"
              :options="categoryChoices"
            />
          </div>
          <UiButton
            type="button"
            class="col-span-full justify-self-start max-md:h-11"
            variant="outline"
            @click="showRepayment('list')"
            >{{ t('repayment.title') }}</UiButton
          >
          <UiButton
            v-if="selectable"
            class="col-span-full justify-self-start max-md:h-11"
            type="button"
            variant="outline"
            :aria-pressed="selecting"
            @click="toggleSelection"
            >{{ t('transactions.filter.select') }}</UiButton
          >
        </template>
        <div v-if="filtered" class="col-span-2 flex items-end">
          <UiButton type="button" variant="ghost" class="max-md:h-11" @click="reset">
            {{ t('transactions.filter.reset') }}
          </UiButton>
        </div>
      </form>
    </template>
    <template #empty-action>
      <UiButton v-if="filtered" variant="outline" class="max-md:h-11" @click="reset">
        {{ t('transactions.filter.reset') }}
      </UiButton>
      <UiButton v-else as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/connections')">{{ t('accounts.empty.action') }}</NuxtLink>
      </UiButton>
    </template>

    <PendingRows :items="pendingRows" :failed="pendingFailed" show-account @retry="pending.refetch()" />
    <section v-if="rows.length > 0" class="flex flex-col gap-3">
      <h2 v-if="hasPending" class="sr-only">{{ t('transactions.booked') }}</h2>
      <div role="status" :class="{ 'sr-only': !reports.length }">
        <UiAlert v-if="reports.length > 0">
          <UiAlertDescription>
            <template v-for="(report, index) in reports" :key="index">
              <p>
                {{
                  t(
                    `projects.selection.${report.action}.done`,
                    { count: report.result.changed, name: report.project },
                    report.result.changed,
                  )
                }}
              </p>
              <p v-if="report.result.moved > 0">
                {{ t('projects.selection.moved', { count: report.result.moved }, report.result.moved) }}
              </p>
              <p v-for="item in report.result.skipped" :key="item.reason">
                {{ t(skipReasonKey(item.reason), { count: item.count }, item.count) }}
              </p>
            </template>
          </UiAlertDescription>
        </UiAlert>
      </div>
      <div
        v-if="selectable && (selecting || selection.length)"
        class="flex flex-wrap items-center gap-x-4 gap-y-2"
      >
        <label class="flex min-h-6 items-center gap-2 text-sm max-md:min-h-11">
          <UiCheckbox
            data-select-all
            :model-value="allSelected"
            @update:model-value="selectAll($event === true)"
          />
          {{ t('projects.selection.all', { count: rows.length }, rows.length) }}
        </label>
        <template v-if="selection.length > 0">
          <UiButton variant="ghost" @click="selectAll(false)">{{ t('nav.clearSelection') }}</UiButton>
          <p class="text-sm font-medium">
            {{ t('projects.selection.count', { count: selection.length }, selection.length) }}
          </p>
          <UiButton size="sm" class="max-md:h-11" @click="startSelection('add')">
            {{ t('projects.selection.add.title') }}
          </UiButton>
          <UiButton
            v-if="selection.some((row) => row.project_ids.length > 0)"
            variant="outline"
            size="sm"
            class="max-md:h-11"
            @click="startSelection('remove')"
          >
            {{ t('projects.selection.remove.title') }}
          </UiButton>
        </template>
      </div>
      <ExcludedBookings :count="transactions.data.value?.pages[0]?.excluded_bookings" />
      <TransactionRows
        v-model:selected="selected"
        grouped
        :selectable="selectable"
        :items="rows"
        :label="t('transactions.booked')"
        :more="transactions.hasNextPage.value"
        :busy="transactions.asyncStatus.value === 'loading'"
        show-account
        :selecting="selecting"
        @more="transactions.loadNextPage()"
        @categorize="correcting = rows.find((row) => row.id === $event) ?? null"
      />
    </section>

    <template #dialogs>
      <CategoryFlow v-model:transaction="correcting" />

      <ProjectSelectionDialog
        v-model:open="selectionOpen"
        :action="action"
        :transactions="selection"
        @done="finished"
        @close-auto-focus="focusAfterSelection"
      />
    </template>
  </ViewFrame>
</template>
