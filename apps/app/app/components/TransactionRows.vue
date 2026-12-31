<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script
  setup
  lang="ts"
  generic="
    Row extends Pick<
      Transaction,
      | 'id'
      | 'account_name'
      | 'booking_date'
      | 'amount'
      | 'currency'
      | 'counterparty_name'
      | 'purpose'
      | 'title'
      | 'title_key'
    > & {
      day_totals?: Record<string, string>
      day_total_eur?: string
      amount_eur?: string
      original_currency?: string
      original_amount?: string
      counted_eur?: string
      day_total?: string
      matched_user_id?: string
      matched_person_id?: string
      contribution_conflict?: boolean
      counterparty_iban?: string
      own_transfer?: boolean
      source?: Transaction['source']
      category_id?: Transaction['category_id']
      category_source?: Transaction['category_source']
      suggestion?: Transaction['suggestion']
      project_ids?: Transaction['project_ids']
      space_id?: Transaction['space_id']
      tax_mark_id?: Transaction['tax_mark_id']
      counted_amount?: string | null
    }
  "
>
import { ReceiptText, ChevronRight } from '@lucide/vue'
import type { Transaction } from '@cashflut/api-client'

// Transactions, newest first, with the button that loads the next page. The label names the list. A
// row that did not come from a bank says so. With `editable`, a row entered by hand can be changed
// and deleted. A booked transaction has a category, which is a button, and may have a suggested one.
// A pending row has no source and no category. A row behind a figure of the statistics shows what counts, and what was booked
// when that differs, or that it does not count. A row with projects has a button for them, when it
// is in one or an open one can hold it. With `takeOut` a row has the button that takes it out of the
// project of the page. With `selectable` a row has a checkbox. With `taxable` a booked row has the
// button of its tax mark.
const props = defineProps<{
  items: Row[]
  label: string
  grouped?: boolean
  selecting?: boolean
  pending?: boolean
  more?: boolean
  busy?: boolean
  showAccount?: boolean
  editable?: boolean
  takeOut?: boolean
  selectable?: boolean
  taxable?: boolean
}>()
const emit = defineEmits<{
  more: []
  edit: [item: Row]
  remove: [item: Row]
  categorize: [id: string]
  project: [id: string]
  takeOut: [id: string]
  tax: [item: Row]
}>()
const selected = defineModel<string[]>('selected', { default: () => [] })
const { t } = useI18n()
const entryPrefix = 'person:'
const localePath = useLocalePath()
const { titleOf, purposeOf } = useTitle()
const { name, mark } = useCategories()
const { day, nearby, signedMoney } = useFormat()

function select(id: string, on: boolean) {
  selected.value = on ? [...selected.value, id] : selected.value.filter((item) => item !== id)
}

// The projects load only where a row can show them.
const { choices: targets, household, edit } = useHouseholdEntries()
const registering = ref(false)
const target = ref('')
const registration = ref<{ id: string; space: string }>()
const failure = ref<unknown>(null)
const notifyEntry = useNotify()
function register(id: string, space: string) {
  registration.value = { id, space }
  target.value = household.data.value?.people?.[0]?.id ?? ''
  failure.value = null
  registering.value = true
}
async function submitRegistration() {
  const p = household.data.value?.people?.find((e) => e.id === target.value)
  const row = registration.value
  if (!p || !row || household.data.value?.id !== row.space) return
  try {
    await edit.mutateAsync({
      id: row.space,
      person_id: p.id,
      values: {
        name: p.name,
        color: p.color,
        ibans: p.ibans,
        updated_at: p.updated_at,
        transaction_id: row.id,
      },
    })
    registering.value = false
    notifyEntry.success(t('people.saved'))
  } catch (error) {
    failure.value = error
  }
}
const session = useSessionStore()
const projects = useProjectsQuery(
  () => !props.grouped && props.items.some((item) => item.project_ids !== undefined),
)
/** The names of the projects of a row, or the offer to add it. Null without either. */
function projectLabel(item: Row): string | null {
  if (item.project_ids === undefined) return null
  const known = projects.data.value?.items ?? []
  const names = item.project_ids.flatMap((id) => known.find((project) => project.id === id)?.name ?? [])
  if (names.length > 0) return names.join(', ')
  const spaces = [session.me?.personal_space_id, item.space_id]
  const open = known.some((project) => project.closed_at === null && spaces.includes(project.space_id))
  return open ? t('projects.add') : null
}

const list = useTemplateRef('list')
const rows = new Map<string, HTMLElement>()
function keepRow(id: string, element: unknown) {
  if (element instanceof HTMLElement) rows.set(id, element)
  else rows.delete(id)
}

/**
 * The buttons of a suggestion go away after a choice. The category of the row takes the focus, else
 * the row. A choice can also take the row off the list, or the last row and the list with it.
 */
async function focusAfterChoice(id: string) {
  await nextTick()
  const row = rows.get(id)
  const target =
    row?.querySelector<HTMLElement>('[data-category]') ??
    row ??
    list.value ??
    document.querySelector<HTMLElement>('#main h1')
  target?.focus()
}

// For a page whose button of a row takes that row off the list.
defineExpose({ focusRow: (id: string) => rows.get(id)?.focus() })
const totals = computed(() => {
  const days = new Map<string, Map<string, string>>()
  if (props.grouped)
    for (const row of props.items) {
      if (row.day_total_eur) days.set(row.booking_date, new Map([['EUR', row.day_total_eur]]))
    }
  return days
})
let timer: ReturnType<typeof setTimeout> | undefined
let pressed = ''
function cancelPress() {
  clearTimeout(timer)
}
function press(event: PointerEvent, id: string) {
  cancelPress()
  pressed = ''
  if (!props.selectable || event.pointerType !== 'touch' || (event.target as Element).closest('button,label'))
    return
  timer = setTimeout(() => {
    pressed = id
    select(id, !selected.value.includes(id))
  }, 500)
}
function suppress(event: MouseEvent, id: string) {
  if (pressed === id && event.detail) {
    event.preventDefault()
    event.stopPropagation()
    pressed = ''
  }
}
onUnmounted(cancelPress)
</script>

<template>
  <div class="flex flex-col gap-3">
    <ul
      ref="list"
      tabindex="-1"
      :class="!grouped && 'divide-y overflow-hidden rounded-lg border bg-card'"
      class="outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :aria-label="label"
    >
      <li
        v-for="(item, index) in items"
        :key="item.id"
        :ref="(element) => keepRow(item.id, element)"
        tabindex="-1"
        class="group outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
        @pointerdown="press($event, item.id)"
        @pointermove="cancelPress"
        @pointercancel="cancelPress"
        @pointerup="cancelPress"
        @click.capture="suppress($event, item.id)"
      >
        <h3
          v-if="grouped && !pending && items[index - 1]?.booking_date !== item.booking_date"
          class="flex flex-wrap justify-between gap-2 pb-2 text-sm font-semibold"
          :class="{ 'pt-5': index > 0 }"
        >
          <time class="first-letter:uppercase" :datetime="item.booking_date">{{
            nearby(item.booking_date)
          }}</time>
          <span v-for="[unit, total] in totals.get(item.booking_date)" :key="unit">{{
            signedMoney(total, unit)
          }}</span>
        </h3>
        <div
          class="relative flex flex-wrap items-center justify-between gap-2 p-3 md:gap-4"
          :class="
            grouped && [
              pending &&
                '[&_[data-booking]]:opacity-65 [&_[data-category-icon]]:opacity-65 [&_.text-foreground]:opacity-65',
              'border-x border-b bg-card lg:grid lg:grid-cols-[36px_minmax(0,1fr)_152px] lg:gap-3.5 lg:px-4 lg:py-2.5 max-lg:grid max-lg:grid-cols-[auto_minmax(0,1.4fr)_minmax(0,1fr)] max-lg:gap-y-0',
              (pending ? index === 0 : items[index - 1]?.booking_date !== item.booking_date) &&
                'rounded-t-xl border-t',
              (pending ? index === items.length - 1 : items[index + 1]?.booking_date !== item.booking_date) &&
                'rounded-b-xl',
            ]
          "
        >
          <div
            v-if="selectable || grouped || pending"
            data-testid="booking-mark"
            :class="grouped ? 'size-9 max-lg:row-span-2' : 'size-8'"
            class="relative z-10 flex shrink-0 items-center justify-center"
          >
            <div
              :class="
                selectable &&
                (selecting || selected.length
                  ? 'invisible'
                  : 'group-has-[label:focus-within]:invisible md:group-hover:invisible')
              "
            >
              <CategoryMark :mark="mark(item.category_id) ?? {}" :large="grouped" />
            </div>
            <label
              v-if="selectable"
              :class="
                !selecting &&
                !selected.length &&
                'pointer-events-none opacity-0 focus-within:pointer-events-auto focus-within:opacity-100 md:group-hover:pointer-events-auto md:group-hover:opacity-100'
              "
              class="absolute flex size-8 shrink-0 items-center justify-center max-md:size-11"
            >
              <UiCheckbox
                :model-value="selected.includes(item.id)"
                @update:model-value="select(item.id, $event === true)"
              />
              <span class="sr-only">
                {{
                  t('projects.selection.row', {
                    name: titleOf(item),
                    date: day(item.booking_date),
                  })
                }}
              </span>
            </label>
          </div>
          <div
            class="min-w-0 grow basis-24"
            :class="
              grouped &&
              'max-lg:contents lg:grid lg:grid-cols-[minmax(0,2.2fr)_minmax(0,1fr)_minmax(0,1fr)] lg:items-center lg:gap-3.5'
            "
          >
            <div class="min-w-0" :class="grouped && 'max-lg:col-start-2 max-lg:row-start-1'">
              <NuxtLink
                :to="localePath(pending ? '/transactions/pending/' + item.id : '/transactions/' + item.id)"
                :data-booking="item.id"
                class="font-medium break-words hover:underline"
                :class="(grouped || pending) && 'after:absolute after:inset-0'"
              >
                {{ titleOf(item) }}
              </NuxtLink>
              <p
                v-if="purposeOf(item)"
                class="text-sm break-words text-muted-foreground"
                :class="grouped && 'max-lg:hidden'"
              >
                {{ purposeOf(item) }}
              </p>
              <p v-if="!grouped" class="text-xs break-words text-muted-foreground">
                <time :datetime="item.booking_date">{{ day(item.booking_date) }}</time>
                <template v-if="showAccount"> · {{ item.account_name }}</template>
              </p>
              <p v-if="item.matched_user_id || item.matched_person_id" class="text-sm">
                {{
                  t('people.match', {
                    name:
                      targets.find(
                        (c) => c.value === (item.matched_user_id ?? entryPrefix + item.matched_person_id),
                      )?.label ?? '',
                  })
                }}
              </p>
              <p v-if="item.contribution_conflict" class="text-sm">{{ t('people.conflict') }}</p>
            </div>
            <UiButton
              v-if="item.category_id !== undefined"
              data-category
              variant="ghost"
              size="sm"
              :class="
                grouped && [
                  'relative w-fit rounded-full border px-2 text-xs max-lg:col-start-2 max-lg:row-start-2',
                  !item.category_id && 'border-dashed border-(--category-amber) text-(--category-amber)',
                ]
              "
              class="h-auto min-w-0 justify-start wrap-anywhere max-w-full py-1 text-left whitespace-normal max-md:min-h-11"
              @click="emit('categorize', item.id)"
            >
              <span class="sr-only">{{ t('category.of') }}</span>
              <CategoryMark v-if="!grouped && !selectable" :mark="mark(item.category_id)" />
              <span
                v-if="grouped && item.category_id"
                class="size-2 shrink-0 rounded-full"
                :style="{
                  backgroundColor: 'var(--category-' + (mark(item.category_id)?.color ?? 'slate') + '-fill)',
                }"
              />
              <span :class="grouped && 'max-lg:truncate'">
                {{ grouped && !item.category_id ? t('transactions.filter.choose') : name(item.category_id) }}
              </span>
              <span v-if="item.category_source === 'ai'">{{ t('categorySource.ai') }}</span>
              <span class="sr-only"> {{ titleOf(item) }}, {{ day(item.booking_date) }} </span>
            </UiButton>
            <span
              v-if="grouped && showAccount"
              class="block text-sm break-words text-muted-foreground col-start-3 max-lg:row-start-2 max-lg:truncate max-lg:text-right max-lg:text-xs"
              :title="item.account_name"
              >{{ item.account_name }}</span
            >
            <div
              class="flex flex-wrap items-center gap-1"
              :class="grouped && 'relative max-lg:col-start-2 max-lg:col-end-4 lg:col-span-full empty:hidden'"
            >
              <UiButton
                v-if="
                  item.source &&
                  item.space_id &&
                  item.space_id === session.household?.id &&
                  item.counterparty_iban &&
                  !item.matched_user_id &&
                  !item.matched_person_id &&
                  household.data.value?.people?.length
                "
                variant="outline"
                size="sm"
                class="self-start"
                @click="register(item.id, item.space_id)"
                >{{ t('people.register') }}</UiButton
              >
              <CategorySuggestion :transaction="item" :done="() => focusAfterChoice(item.id)" />
              <UiButton
                v-if="!grouped && projectLabel(item) !== null"
                variant="ghost"
                size="sm"
                class="h-auto max-w-full py-1 text-left whitespace-normal underline max-md:min-h-11"
                @click="emit('project', item.id)"
              >
                <span v-if="item.project_ids?.length" class="sr-only">{{ t('projects.of') }}</span>
                {{ projectLabel(item) }}
                <span class="sr-only"> {{ titleOf(item) }}, {{ day(item.booking_date) }} </span>
              </UiButton>
              <p v-if="item.source && item.source !== 'bank'">
                <UiBadge variant="secondary">{{ t(`transactionSource.${item.source}`) }}</UiBadge>
              </p>
              <p v-if="item.counted_amount === null">
                <UiBadge variant="secondary">{{ t('projects.notCounted') }}</UiBadge>
              </p>
              <div v-if="taxable && item.tax_mark_id !== undefined">
                <UiButton
                  :variant="item.tax_mark_id ? 'secondary' : 'ghost'"
                  size="sm"
                  class="max-md:h-11"
                  @click="emit('tax', item)"
                >
                  <ReceiptText aria-hidden="true" />
                  <span :class="grouped && 'sr-only'">{{
                    item.tax_mark_id ? t('tax.mark.edit') : t('tax.mark.add')
                  }}</span>
                  <span class="sr-only"> {{ titleOf(item) }}, {{ day(item.booking_date) }} </span>
                </UiButton>
              </div>
              <div v-if="takeOut">
                <UiButton variant="outline" size="sm" class="max-md:h-11" @click="emit('takeOut', item.id)">
                  {{ t('projects.takeOut') }}
                  <span class="sr-only"> {{ titleOf(item) }}, {{ day(item.booking_date) }} </span>
                </UiButton>
              </div>
              <div v-if="editable && item.source === 'manual'" class="mt-1 flex flex-wrap gap-2">
                <UiButton
                  variant="outline"
                  size="sm"
                  class="max-md:h-11"
                  :aria-label="
                    t('transactions.editName', {
                      name: titleOf(item),
                      date: day(item.booking_date),
                    })
                  "
                  @click="emit('edit', item)"
                >
                  {{ t('transactions.edit') }}
                </UiButton>
                <UiButton
                  variant="outline"
                  size="sm"
                  class="max-md:h-11"
                  :aria-label="
                    t('transactions.removeName', {
                      name: titleOf(item),
                      date: day(item.booking_date),
                    })
                  "
                  @click="emit('remove', item)"
                >
                  {{ t('transactions.remove') }}
                </UiButton>
              </div>
            </div>
          </div>
          <div
            class="ml-auto flex min-w-0 max-w-full items-center gap-2 wrap-anywhere"
            :class="grouped && 'max-lg:col-start-3 max-lg:row-start-1 lg:gap-3.5'"
          >
            <div class="flex min-w-0 flex-col items-end gap-0.5" :class="grouped && 'lg:w-[120px]'">
              <UiBadge v-if="fullyRepaid(item.amount, item.counted_amount)" variant="secondary">{{
                t('repayment.settled')
              }}</UiBadge>
              <p class="font-semibold tabular-nums">
                <SignedAmount
                  :amount="item.counted_eur ?? item.amount_eur ?? item.counted_amount ?? item.amount"
                  :currency="item.counted_eur || item.amount_eur ? 'EUR' : item.currency"
                  :transfer="item.own_transfer"
                />
              </p>
              <p
                v-if="(item.counted_eur || item.amount_eur) && item.currency !== 'EUR'"
                class="text-xs text-muted-foreground tabular-nums"
              >
                {{ signedMoney(item.counted_amount ?? item.amount, item.currency) }}
              </p>
              <p
                v-if="
                  item.original_amount && item.original_currency && item.original_currency !== item.currency
                "
                class="text-xs text-muted-foreground tabular-nums"
              >
                {{ signedMoney(item.original_amount, item.original_currency) }}
              </p>
              <p
                v-if="
                  item.counted_amount !== undefined &&
                  item.counted_amount !== null &&
                  !sameAmount(item.counted_amount, item.amount)
                "
                class="text-xs text-muted-foreground tabular-nums"
              >
                {{ t('statistics.booked', { amount: signedMoney(item.amount, item.currency) }) }}
              </p>
            </div>
            <ChevronRight
              v-if="grouped || pending"
              class="size-4 shrink-0 text-muted-foreground lg:size-4.5"
              aria-hidden="true"
            />
          </div>
        </div>
      </li>
    </ul>
    <UiButton
      v-if="more"
      variant="outline"
      class="self-center max-md:h-11"
      :disabled="busy"
      @click="emit('more')"
    >
      {{ t('transactions.more') }}
    </UiButton>
  </div>
  <FormDialog
    v-if="registering"
    v-model:open="registering"
    :title="t('people.register')"
    :description="t('people.registerHint')"
    :submit-label="t('people.register')"
    :busy="edit.isLoading.value"
    :failure="failure"
    @submit="submitRegistration"
  >
    <SelectField
      v-model="target"
      :label="t('people.name')"
      :options="(household.data.value?.people ?? []).map((p) => ({ value: p.id, label: p.name }))"
    />
  </FormDialog>
</template>
