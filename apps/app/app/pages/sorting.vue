<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas, Transaction } from '@cashflut/api-client'
import type { SortingFilter } from '~/composables/useQueries'

const { t } = useI18n()
useHead({ title: () => t('nav.sorting') })
const route = useRoute()
const router = useRouter()
const session = useSessionStore()
const notify = useNotify()
const { day } = useFormat()
const { titleOf } = useTitle()
const { name, mark, options } = useCategories()
const { reviewSorting, undoSorting } = useMutations(returnToList)
const sections = ['unsorted', 'suggested', 'proposals', 'recent', 'runs'] as const
const spaces = computed(() => [
  { value: session.me?.personal_space_id ?? '', label: t('accounts.personal') },
  ...(session.me?.household ? [{ value: session.me.household.id, label: session.me.household.name }] : []),
])
const param = (key: string) => (typeof route.query[key] === 'string' ? route.query[key] : undefined)
const space = computed(
  () => spaces.value.find((s) => s.value === param('space'))?.value ?? spaces.value[0]?.value ?? '',
)
const section = computed(() => sections.find((s) => s === param('section')) ?? 'unsorted')
const windowRange = computed(() =>
  param('since') && param('through') ? { since: param('since'), through: param('through') } : undefined,
)
const filter = computed<SortingFilter>(() => ({
  section: section.value,
  reference: param('reference'),
  cursor: param('cursor'),
  ...(section.value === 'recent' ? windowRange.value : {}),
}))
const query = useSortingQuery(space, filter)
const page = query.data
const status = computed(() => pickViewStatus(query.status.value, page.value?.groups.length ?? 0))
const choices = ref<Record<string, string>>({})
const correcting = ref<Transaction | null>(null)
const confirming = ref(false)
const ruleOpen = ref(false)
const draft = computed(() => {
  const rule = selected.value?.rule
  return rule
    ? {
        category_id: rule.category_id,
        priority: String(rule.priority),
        counterparty: rule.counterparty ?? '',
        counterparty_iban: rule.counterparty_iban ?? '',
        direction: rule.direction ?? 'both',
      }
    : undefined
})
const selected = ref<Schemas['SortingGroup']>()
// An approval that was refused needs the version the group has now.
const proposal = computed(
  () => page.value?.groups.find((group) => group.id === selected.value?.id) ?? selected.value,
)
const busy = computed(() => reviewSorting.isLoading.value || undoSorting.isLoading.value)
watch(
  space,
  () => {
    selected.value = undefined
    confirming.value = false
    ruleOpen.value = false
    choices.value = {}
    correcting.value = null
  },
  { flush: 'sync' },
)
function go(next: string, reference?: string, cursor?: string, id = space.value) {
  void router.push({
    query: {
      space: id,
      section: next,
      reference,
      cursor,
      ...(next === 'recent' && section.value === 'recent' ? windowRange.value : {}),
    },
  })
}
watch(
  [page, query.asyncStatus],
  async ([data, state]) => {
    if (state !== 'idle' || !data || query.error.value || windowRange.value || section.value !== 'recent')
      return
    const id = space.value
    await nextTick()
    if (data !== page.value || space.value !== id || section.value !== 'recent') return
    await router.replace({ query: { ...route.query, space: id, since: data.since, through: data.through } })
    try {
      await reviewSorting.mutateAsync({ id, action: { action: 'acknowledge', through: data.through } })
    } catch (e) {
      notify.failure(e)
    }
  },
  { flush: 'post', immediate: true },
)
// Leave a resolved detail before mutation invalidation refetches its missing reference.
async function returnToList() {
  if (!param('reference')) return
  await router.replace({
    query: {
      space: space.value,
      section: section.value,
      ...(section.value === 'recent' ? windowRange.value : {}),
    },
  })
}
async function change(g: Schemas['SortingGroup'], action: Schemas['SortingAction']['action']) {
  if (action === 'approve' && g.rule) {
    selected.value = g
    ruleOpen.value = true
    return
  }
  try {
    await reviewSorting.mutateAsync({
      id: space.value,
      action: {
        action,
        id: g.id,
        version: g.version,
        category_id: action === 'assign' ? choices.value[g.id] : undefined,
      },
    })
    notify.success(t('sorting.saved'))
  } catch (e) {
    notify.failure(e)
  }
}
async function undo(run_id: string, transaction_id?: string) {
  try {
    await undoSorting.mutateAsync({
      id: space.value,
      run_id,
      transaction_id,
      version: transaction_id ? undefined : selected.value?.version,
    })
    notify.success(t('sorting.saved'))
  } catch (e) {
    notify.failure(e)
  }
}
function confirmRun(group: Schemas['SortingGroup']) {
  selected.value = group
  confirming.value = true
}
// Without an entry in any section there is none to send the reader to.
const waiting = computed(() => sections.some((s) => s !== 'runs' && page.value?.[s]))
function count(s: (typeof sections)[number]) {
  return s === 'runs' ? '' : (page.value?.[s] ?? '')
}
</script>
<template>
  <div>
    <ViewFrame
      :title="t('nav.sorting')"
      :status="status"
      :error="query.error.value"
      :empty-title="t('sorting.empty')"
      :empty-text="t(waiting ? 'sorting.emptyText' : 'sorting.emptyAll')"
      @retry="query.refetch()"
    >
      <template #filters>
        <SelectField
          :model-value="space"
          :options="spaces"
          :label="t('transactions.filter.space')"
          @update:model-value="go('unsorted', undefined, undefined, $event)"
        />
        <div class="flex flex-wrap gap-2">
          <UiButton
            v-for="s in sections"
            :key="s"
            class="min-h-11"
            :variant="section === s ? 'default' : 'outline'"
            :aria-pressed="section === s"
            @click="go(s)"
            >{{ t(`sorting.${s}`) }} {{ count(s) }}</UiButton
          >
        </div>
        <UiButton
          v-if="param('reference') || param('cursor')"
          class="min-h-11 self-start"
          variant="outline"
          @click="go(section)"
          >{{ t('sorting.back') }}</UiButton
        >
      </template>
      <article
        v-for="g in page?.groups"
        :key="g.id"
        class="flex min-w-0 flex-col gap-3 rounded-xl border p-4"
      >
        <h2 class="font-semibold break-words">
          {{ g.label || (g.applied_at ? day(g.applied_at.slice(0, 10)) : t('sorting.unknown')) }} ·
          {{ t('sorting.count', g.count) }}
        </h2>
        <p v-if="g.category_kind">
          {{ t(`categoryKind.${g.category_kind}`) }} ·
          <CategoryMark :mark="mark(g.category_id)" />
          {{ g.category_id ? name(g.category_id) : t('sorting.top') }}
        </p>
        <p v-else-if="g.category_id" class="flex items-center gap-2">
          <CategoryMark :mark="mark(g.category_id)" /><span class="min-w-0 wrap-anywhere">{{
            name(g.category_id)
          }}</span>
        </p>
        <div class="flex flex-wrap items-end gap-2">
          <UiButton
            v-if="!param('reference')"
            class="min-h-11"
            variant="outline"
            @click="go(section, g.id)"
            >{{ t('sorting.inspect') }}</UiButton
          >
          <template v-if="section === 'runs' || section === 'recent'">
            <UiButton class="min-h-11" variant="outline" :disabled="busy" @click="confirmRun(g)">{{
              t('sorting.undoRun')
            }}</UiButton>
          </template>
          <template v-else-if="g.kind">
            <UiButton class="min-h-11" :disabled="busy" @click="change(g, 'approve')">{{
              g.rule ? t('rule.preview.action') : t('sorting.approve')
            }}</UiButton>
            <UiButton class="min-h-11" variant="outline" :disabled="busy" @click="change(g, 'reject')">{{
              t('sorting.reject')
            }}</UiButton>
          </template>
          <template v-else>
            <template v-if="g.category_id">
              <UiButton class="min-h-11" :disabled="busy" @click="change(g, 'accept')">{{
                t('category.suggestion.accept')
              }}</UiButton>
              <UiButton class="min-h-11" variant="outline" :disabled="busy" @click="change(g, 'dismiss')">{{
                t('category.suggestion.dismiss')
              }}</UiButton>
            </template>
            <SelectField
              :model-value="choices[g.id] ?? ''"
              class="min-w-0 flex-1 basis-48"
              :options="options(space)"
              :label="t('transactions.filter.category')"
              @update:model-value="choices[g.id] = $event"
            />
            <UiButton class="min-h-11" :disabled="busy || !choices[g.id]" @click="change(g, 'assign')">{{
              t('sorting.assign')
            }}</UiButton>
          </template>
        </div>
        <div
          v-for="item in page?.items"
          :key="item.id"
          class="flex flex-wrap items-center gap-2 border-t pt-3"
        >
          <div class="max-w-[45rem] min-w-0 flex-1 basis-60 break-words">
            <p>{{ titleOf(item) }} · {{ day(item.booking_date) }}</p>
            <p>
              <SignedAmount :amount="item.amount" :currency="item.currency" :transfer="item.own_transfer" /> ·
              <CategoryMark :mark="mark(item.category_id)" />
              {{ name(item.category_id) }}
            </p>
            <p v-if="item.category_source === 'ai'">{{ t('categorySource.ai') }} {{ item.ai_score }}</p>
            <p v-if="item.suggestion">
              <CategoryMark :mark="mark(item.suggestion.category_id)" />
              {{ name(item.suggestion.category_id) }} {{ item.suggestion.ai_score }}
            </p>
          </div>
          <UiButton class="min-h-11" variant="outline" @click="correcting = item">{{
            t('sorting.correct')
          }}</UiButton>
          <UiButton
            v-if="item.ai_run_id"
            class="min-h-11"
            variant="outline"
            :disabled="busy"
            @click="undo(item.ai_run_id, item.id)"
            >{{ t('sorting.undo') }}</UiButton
          >
        </div>
      </article>
      <UiButton
        v-if="page?.next_cursor"
        class="min-h-11"
        @click="go(section, param('reference'), page.next_cursor)"
        >{{ t('sorting.next') }}</UiButton
      >
    </ViewFrame>
    <RuleDialog
      v-model:open="ruleOpen"
      :space-id="space"
      :draft="draft"
      :proposal="proposal"
      require-preview
      :after-save="returnToList"
    />
    <CategoryFlow v-model:transaction="correcting" :after-save="returnToList" />
    <ConfirmDialog
      v-model:open="confirming"
      :title="t('sorting.undoRun')"
      :description="t('sorting.confirm', selected?.count ?? 0)"
      :confirm-label="t('sorting.undo')"
      @confirm="selected && undo(selected.id)"
    />
  </div>
</template>
