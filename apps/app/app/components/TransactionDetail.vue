<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'

const props = defineProps<{ id: string; pending?: boolean }>()
const { t } = useI18n()
const { day, signedMoney } = useFormat()
const { titleOf } = useTitle()
const { name, mark } = useCategories()
const localePath = useLocalePath()
const router = useRouter()
const session = useSessionStore()
// A deletion refreshes every list, and the booking of this panel is gone by then.
const deleted = ref(false)
const query = useTransactionDetail(props.id, !!props.pending, () => !deleted.value)
const row = query.data
const booked = computed(() => (row.value && 'booking_date' in row.value ? row.value : null))
const recipient = useRecipient(
  () => props.id,
  () => {
    const item = booked.value
    return !deleted.value && item && (item.counterparty_name || item.counterparty_iban)
      ? recipientFilter({}, item.booking_date, item.amount, item.currency, !!session.household)
      : null
  },
)
const historySummary = computed(() => recipient.data.value?.pages[0])
const status = computed(() => pickViewStatus(query.status.value, row.value ? 1 : 0))
const correcting = ref<Transaction | null>(null)
const grouping = ref<Transaction | null>(null)
const marking = ref<TaxMarkTarget | null>(null)
const accounts = useAccountsQuery()
const projects = useProjectsQuery(() => !!booked.value)
const editable = computed(
  () =>
    booked.value?.source === 'manual' &&
    accounts.data.value?.items.some(
      (account) => account.id === booked.value?.account_id && account.managed_by.user_id === session.me?.id,
    ),
)
const editing = ref(false)
const removing = ref(false)
const warning = useTaxWarning(() => (removing.value ? { transaction_id: props.id } : null))
const { removeTransaction } = useMutations()
const notify = useNotify()
const errorText = useErrorText()
async function remove() {
  if (!editable.value) return
  deleted.value = true
  try {
    await removeTransaction.mutateAsync(props.id)
    notify.success(t('transactions.removed'))
    back()
  } catch (error) {
    deleted.value = false
    notify.failure(error)
  }
}
const fields = computed(() => {
  const item = row.value
  if (!item) return []
  const details: Record<string, string | null | undefined> = {
    partner: item.counterparty_name,
  }
  if ('booking_date' in item) {
    Object.assign(details, {
      valueDate: item.value_date && day(item.value_date),
      projects: projects.data.value?.items
        .filter((project) => item.project_ids.includes(project.id))
        .map((project) => project.name)
        .join(', '),
      source: t(`transactionSource.${item.source}`),
      code: item.bank_code,
      merchant: item.merchant_category_code,
      ...item.bank_details,
    })
    if (item.bank_details?.transaction_date)
      details.transaction_date = day(item.bank_details.transaction_date)
  }
  return Object.entries(details).filter(([, value]) => value)
})
useHead({ title: () => t('detail.title') })
function back() {
  if (session.returnRow?.detail === location.pathname && history.state?.back === session.returnRow.from)
    router.back()
  else void router.replace(localePath('/transactions'))
}
const euro = 'EUR'
</script>

<template>
  <div>
    <TransactionsView behind-panel />
    <CustomDetailPanel
      :open="true"
      :title="row ? titleOf(row) : t('detail.title')"
      :description="
        row ? day('date' in row ? row.date : row.booking_date) + ' · ' + row.account_name : undefined
      "
      :close-label="t('dialog.close')"
      @update:open="!$event && back()"
    >
      <template #mark><CategoryMark :mark="mark(booked?.category_id) ?? {}" /></template>
      <UiSkeleton v-if="status === 'loading'" class="h-40" role="status" :aria-label="t('states.loading')" />
      <div v-else-if="query.error.value || !row" role="alert">
        <p>{{ query.error.value ? errorText(query.error.value) : t('detail.missing') }}</p>
        <UiButton variant="outline" @click="query.refetch()">{{ t('states.error.retry') }}</UiButton>
      </div>
      <article v-if="row" class="grid min-w-0 gap-5">
        <header class="space-y-2">
          <p class="text-3xl font-semibold tabular-nums wrap-anywhere">
            <SignedAmount
              :amount="booked?.amount_eur ?? row.amount"
              :currency="booked?.amount_eur ? euro : row.currency"
              :transfer="row.own_transfer"
            />
            <span
              v-if="booked?.amount_eur && row.currency !== euro"
              class="block text-sm text-muted-foreground"
              >{{ signedMoney(row.amount, row.currency) }}</span
            >
            <span
              v-if="
                booked?.original_amount &&
                booked.original_currency &&
                booked.original_currency !== row.currency
              "
              class="block text-sm text-muted-foreground"
              >{{ signedMoney(booked.original_amount, booked.original_currency) }}</span
            >
          </p>
          <p v-if="row.purpose" class="wrap-anywhere text-muted-foreground">{{ row.purpose }}</p>
        </header>
        <p v-if="pending">{{ t('transactions.pending.text') }}</p>
        <div v-if="booked" class="grid min-w-0 gap-2">
          <UiButton
            class="h-auto min-h-11 whitespace-normal wrap-anywhere"
            variant="outline"
            @click="correcting = booked"
          >
            <CategoryMark :mark="mark(booked.category_id) ?? {}" />{{ t('category.of') }}
            {{ booked.category_id ? name(booked.category_id) : t('transactions.filter.choose') }}</UiButton
          >
          <UiButton
            class="h-auto min-h-11 whitespace-normal wrap-anywhere"
            variant="outline"
            @click="grouping = booked"
            >{{ t('detail.projects') }}</UiButton
          >
        </div>
        <template v-if="booked">
          <div class="flex flex-wrap gap-2">
            <template v-if="editable">
              <UiButton variant="outline" @click="editing = true">{{ t('transactions.edit') }}</UiButton>
              <UiButton variant="outline" @click="removing = true">{{ t('transactions.remove') }}</UiButton>
            </template>
            <UiButton variant="outline" @click="marking = taxTargetOf(booked)">{{
              booked.tax_mark_id ? t('tax.mark.edit') : t('tax.mark.add')
            }}</UiButton>
            <UiButton v-if="!sameAmount(booked.amount, '0')" as-child variant="outline"
              ><NuxtLink :to="{ path: localePath('/transactions'), query: { repayment: booked.id } }">{{
                t('repayment.title')
              }}</NuxtLink></UiButton
            >
          </div>
        </template>
        <CopyBlock v-if="row.counterparty_iban" :label="t('detail.iban')" :value="row.counterparty_iban" />
        <CopyBlock v-if="row.own_iban" :label="t('detail.own')" :value="row.own_iban" />
        <dl class="divide-y">
          <div v-for="[key, value] in fields" :key="key" class="grid gap-1 py-3 sm:grid-cols-[12rem_1fr]">
            <dt class="text-sm text-muted-foreground">{{ t(`detail.${key}`) }}</dt>
            <dd class="min-w-0 break-words whitespace-pre-wrap">{{ value }}</dd>
          </div>
        </dl>
        <template v-if="booked">
          <NuxtLink
            v-if="booked.counterparty_name || booked.counterparty_iban"
            class="underline"
            :to="localePath('/recipients/' + booked.id)"
            >{{ t('recipient.open') }}</NuxtLink
          >
          <ExcludedBookings :count="historySummary?.excluded_bookings" />
          <p v-if="historySummary?.total" class="text-sm text-muted-foreground">
            {{
              t('recipient.total', {
                count: historySummary.count,
                amount: signedMoney(historySummary.total, euro),
              })
            }}
          </p>
          <PaymentPicker :booking="booked" :accounts="accounts.data.value?.items ?? []" />
          <p>
            {{
              booked.category_source ? t(`categorySource.${booked.category_source}`) : t('category.notSorted')
            }}
          </p>
          <CategorySuggestion :transaction="booked" :done="() => query.refetch()" />
        </template>
      </article>
      <div>
        <template v-if="editable && booked">
          <TransactionDialog v-model:open="editing" :account-id="booked.account_id" :transaction="booked" />
          <ConfirmDialog
            v-model:open="removing"
            :title="t('transactions.confirmTitle', { date: day(booked.booking_date) })"
            :description="
              t('transactions.confirmText', {
                amount: signedMoney(booked.amount, booked.currency),
                name: titleOf(booked),
              })
            "
            :confirm-label="t('transactions.remove')"
            :note="warning.note.value"
            :blocked="warning.blocked.value"
            @confirm="remove"
          />
        </template>
        <CategoryFlow v-model:transaction="correcting" />
        <ProjectFlow v-model:transaction="grouping" />
        <TaxMarkDialog v-model:target="marking" />
      </div>
    </CustomDetailPanel>
  </div>
</template>
