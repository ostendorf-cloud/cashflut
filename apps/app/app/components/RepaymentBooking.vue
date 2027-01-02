<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'
const props = defineProps<{ id: string }>()
const emit = defineEmits<{ show: [id: string] }>()
const { t, locale } = useI18n()
const { money, signedMoney, day } = useFormat()
const { titleOf } = useTitle()
const session = useSessionStore()
const area = useRepaymentArea()
const { save, busy, failure } = useRepaymentAction()
const booking = useRepaymentBooking(props.id)
const entry = booking.data
const details = computed(() => entry.value?.repayment)
const purchase = computed(() => isNegative(entry.value?.amount ?? ''))
const payer = ref('')
watch(
  () => details.value?.payer,
  (value) => {
    payer.value = value ?? ''
  },
  { immediate: true },
)
const query = ref('')
const search = ref('')
const choices = useTransactionsQuery(() => ({ ...noFilters, q: search.value }))
const rows = ref<{ other: Transaction; amount: string }[]>([])
const input = computed(
  () =>
    entry.value && repaymentInput(locale.value, entry.value, rows.value, session.me?.personal_space_id ?? ''),
)
function label(row: Transaction) {
  return [
    titleOf(row),
    day(row.booking_date),
    signedMoney(row.amount, row.currency),
    area(row.space_id),
  ].join(' · ')
}
const options = computed(
  () =>
    choices.data.value?.pages
      .flatMap((p) => p.items)
      .filter(
        (item) =>
          item.currency === entry.value?.currency &&
          isNegative(item.amount) !== purchase.value &&
          /[1-9]/.test(item.amount) &&
          !rows.value.some((r) => r.other.id === item.id),
      ) ?? [],
)
const chosen = ref('')
function add() {
  const other = options.value.find((item) => item.id === chosen.value)
  if (other) rows.value.push({ other, amount: '' })
  chosen.value = ''
}
async function allocate() {
  if (input.value && (await save({ kind: 'allocate', input: input.value }))) rows.value = []
}
const undo = ref('')
const confirming = ref(false)
function askUndo(id: string) {
  undo.value = id
  confirming.value = true
}
function findBookings() {
  search.value = query.value.trim()
  chosen.value = ''
}
</script>
<template>
  <div class="grid min-w-0 gap-4 [&>button]:justify-self-start">
    <UiButton v-if="booking.error.value" variant="outline" @click="booking.refetch()">{{
      t('states.error.retry')
    }}</UiButton>
    <UiSkeleton v-else-if="!entry || !details" class="h-24" />
    <template v-else>
      <h3 class="font-semibold">{{ label(entry) }}</h3>
      <p v-if="details.needs_review" role="status">{{ t('repayment.review') }}</p>
      <p>
        {{
          t('repayment.balance', {
            booked: money(details.booked, entry.currency),
            allocated: money(details.allocated, entry.currency),
            available: money(details.available, entry.currency),
            personal: money(details.personal_available, entry.currency),
          })
        }}
      </p>
      <p v-if="failure" role="alert">{{ failure }} {{ t('repayment.retry') }}</p>
      <div v-for="link in details.links" :key="link.id" class="flex flex-wrap items-center gap-2">
        <UiButton variant="outline" @click="emit('show', link.transaction_id)"
          >{{ day(link.booking_date) }} · {{ money(link.amount, entry.currency) }} ·
          {{ area(link.space_id) }}</UiButton
        >
        <UiBadge v-if="link.source === 'automatic'">{{ t('repayment.automatic') }}</UiBadge>
        <UiButton variant="ghost" :disabled="busy" @click="askUndo(link.id)">{{
          t('repayment.undo')
        }}</UiButton>
      </div>
      <ConfirmDialog
        v-model:open="confirming"
        :title="t('repayment.undo')"
        :description="t('repayment.undoHint')"
        :confirm-label="t('repayment.undo')"
        @confirm="save({ kind: 'undo', id: undo })"
      />
      <template v-if="purchase">
        <TextField
          v-model="payer"
          :label="t('repayment.payer')"
          :hint="t('repayment.expectHint', { area: area(entry.space_id) })"
          :maxlength="200"
        />
        <UiButton
          variant="outline"
          :disabled="busy"
          @click="
            save({ kind: 'expect', id, input: { space_id: entry.space_id, payer: payer.trim() || null } })
          "
          >{{ payer.trim() ? t('repayment.expect') : t('repayment.clear') }}</UiButton
        >
        <RepaymentRule :space-id="entry.space_id" :recipient="entry.counterparty_name" />
      </template>
      <template v-if="!sameAmount(details.available, '0')">
        <p>{{ t('repayment.privateHint') }}</p>
        <form
          v-if="!purchase || rows.length === 0"
          class="grid gap-2 [&>button]:justify-self-start"
          @submit.prevent="findBookings"
        >
          <TextField
            v-model="query"
            type="search"
            :label="purchase ? t('repayment.findPayment') : t('repayment.findPurchase')"
            :maxlength="200"
          />
          <UiButton type="submit" variant="outline">{{ t('repayment.search') }}</UiButton>
          <UiButton v-if="choices.error.value" type="button" @click="choices.refetch()">{{
            t('states.error.retry')
          }}</UiButton>
          <SelectField
            v-model="chosen"
            :label="t('repayment.other')"
            :options="[
              { value: '', label: t('repayment.choose') },
              ...options.map((o) => ({ value: o.id, label: label(o) })),
            ]"
          />
          <UiButton
            v-if="choices.hasNextPage.value"
            type="button"
            variant="ghost"
            @click="choices.loadNextPage()"
            >{{ t('transactions.more') }}</UiButton
          >
          <UiButton type="button" :disabled="!chosen || rows.length >= 50" variant="secondary" @click="add">{{
            t('repayment.add')
          }}</UiButton>
        </form>
        <div
          v-for="(row, index) in rows"
          :key="row.other.id"
          class="grid gap-2 [&>button]:justify-self-start"
        >
          <TextField
            v-model="row.amount"
            :label="label(row.other)"
            inputmode="decimal"
            :hint="t('repayment.part')"
            :maxlength="20"
          />
          <UiButton variant="ghost" @click="rows.splice(index, 1)">{{ t('repayment.remove') }}</UiButton>
        </div>
        <p v-if="rows.length && !input">{{ t('repayment.check') }}</p>
        <UiButton v-if="input" :disabled="busy" @click="allocate">{{
          t('repayment.link', { area: area(input.space_id) })
        }}</UiButton>
      </template>
    </template>
  </div>
</template>
