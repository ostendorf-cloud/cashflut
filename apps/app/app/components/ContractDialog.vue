<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { messageKey } from '~/utils/message-key'
import { amountInput, parseEnteredAmount } from '~/utils/amount'
import type { Schemas, Transaction, Account, Contract, ContractSuggestion } from '@cashflut/api-client'
import {
  bookingForm,
  contractForm,
  contractInput,
  emptyContract,
  suggestionForm,
  type ContractErrors,
} from '~/utils/contract'

// Adds a contract by hand, changes one, or confirms a suggestion with its values.
const props = defineProps<{
  accounts: Account[]
  booking?: Transaction
  detected?: Schemas['PaymentOptions']['interval']
  income?: Schemas['RecurringRow'] | null
  contract: Contract | null
  suggestion: ContractSuggestion | null
}>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const { day, money } = useFormat()
const notify = useNotify()
const { createContract, updateContract, saveIncome } = useMutations()

const form = ref(emptyContract())
const errors = ref<ContractErrors>({})
const failure = ref<unknown>(null)

const starts = ref('')
const ends = ref('')
const effective = ref('')
const raised = ref('')
function editChange(change: Schemas['IncomeChange']) {
  effective.value = change.effective_on
  raised.value = amountInput(locale.value, change.amount)
}
const changeError = ref('')
const target = ref('')
const { choices: targets, session } = useHouseholdEntries()
const shared = computed(
  () =>
    props.accounts.find((a) => a.id === form.value.account_id)?.space.id === session.household?.id &&
    !!session.household,
)
const categories = useCategories()
const category = ref('')
const space = computed(() => props.accounts.find((a) => a.id === form.value.account_id)?.space.id)
const choices = computed(() => [
  { value: '', label: t('payments.fallback') },
  ...categories.options(space.value ?? ''),
])
watch(space, (value, old) => {
  if (old && value !== old && open.value && !choices.value.some((c) => c.value === category.value))
    category.value = ''
})
watch(open, (value) => {
  if (!value) return
  starts.value = props.income?.starts_on ?? ''
  ends.value = props.income?.ends_on ?? ''
  effective.value = ''
  raised.value = ''
  changeError.value = ''
  category.value =
    props.booking?.category_id ?? props.contract?.category_id ?? props.income?.saved_category_id ?? ''
  target.value = props.income?.user_id ?? (props.income?.person_id ? 'person:' + props.income.person_id : '')
  if (props.booking) form.value = bookingForm(locale.value, props.booking, props.detected)
  else if (props.income) {
    const row = props.income
    form.value = {
      ...emptyContract(),
      account_id: row.account_id,
      currency_account: row.account_id,
      currency: row.currency,
      name: row.name,
      amount: amountInput(locale.value, row.full_amount),
      counterparty_name: row.counterparty_name,
      counterparty_iban: row.counterparty_iban,
      next_due_on: row.first_due_on ?? row.next_due_on,
      interval: row.interval,
      interval_count: String(row.interval_count ?? 6),
      interval_unit: row.interval_unit ?? 'month',
    }
  } else if (props.contract) form.value = contractForm(locale.value, props.contract)
  else if (props.suggestion) form.value = suggestionForm(locale.value, props.suggestion)
  else form.value = emptyContract()
  errors.value = {}
  failure.value = null
})

const transferId = useId()
const accepted = ref(false)
const source = computed(() => props.accounts.find((a) => a.id === props.contract?.account_id)?.managed_by)
const destination = computed(() => props.accounts.find((a) => a.id === form.value.account_id)?.managed_by)
const documents = useDocumentCountQuery(() =>
  open.value && props.contract && source.value?.user_id !== destination.value?.user_id
    ? { contract_id: props.contract.id }
    : null,
)
const transfer = computed(
  () =>
    !!props.contract &&
    !!destination.value &&
    source.value?.user_id !== destination.value.user_id &&
    !!documents.data.value?.documents,
)
watch([open, () => form.value.account_id, () => destination.value?.user_id], () => {
  accepted.value = false
})
const accountOptions = computed(() => [
  { value: '', label: t('contracts.dialog.chooseAccount') },
  ...props.accounts.map((account) => ({ value: account.id, label: account.name })),
])
const balanceUnits = computed(
  () => props.accounts.find((a) => a.id === form.value.account_id)?.balances ?? [],
)
watch(
  () => form.value.account_id,
  (id) => {
    if (id && id !== form.value.currency_account && balanceUnits.value.length > 1) {
      form.value.currency_account = id
      form.value.currency = balanceUnits.value[0]!.currency
    }
  },
)
const intervals = computed(() => [
  ...(props.booking ? [{ value: '', label: t('payments.interval') }] : []),
  { value: 'monthly', label: t('contracts.interval.monthly') },
  { value: 'quarterly', label: t('contracts.interval.quarterly') },
  { value: 'custom', label: t('contracts.interval.custom') },
  { value: 'yearly', label: t('contracts.interval.yearly') },
])
const units = computed(() => [
  { value: 'day', label: t('contracts.unit.day') },
  { value: 'week', label: t('contracts.unit.week') },
  { value: 'month', label: t('contracts.unit.month') },
])
const title = computed(() => {
  if (props.income !== undefined)
    return props.income
      ? props.income.estimate
        ? t('recurring.confirm')
        : t('recurring.edit')
      : t('recurring.add')
  if (props.contract) return t('contracts.dialog.editTitle', { name: props.contract.name })
  if (props.suggestion) return t('contracts.dialog.confirmTitle', { name: props.suggestion.name })
  return t('contracts.add')
})

const noteId = useId()
const renewsId = useId()
const savingId = useId()

async function save() {
  const result = contractInput(locale.value, form.value, props.accounts)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  const settings = {
    transaction_id: props.booking?.id,
    category_id: category.value || undefined,
    clear_category:
      (!category.value && !!(props.contract?.category_id || props.income?.saved_category_id)) || undefined,
  }
  Object.assign(result.input, settings)
  try {
    if (props.income !== undefined) {
      const {
        account_id,
        name,
        amount,
        currency,
        interval,
        interval_count,
        interval_unit,
        next_due_on,
        counterparty_name,
        counterparty_iban,
      } = result.input
      const targeted = shared.value && target.value
      const change = parseEnteredAmount(locale.value, raised.value)
      if (!targeted && effective.value && (!change || !/[1-9]/.test(change))) {
        changeError.value = messageKey('contracts.error.amount')
        return
      }
      await saveIncome.mutateAsync({
        id: props.income?.estimate ? undefined : props.income?.id,
        input: {
          starts_on: targeted ? undefined : starts.value,
          ends_on: targeted ? undefined : ends.value,
          amount_changes:
            !targeted && effective.value && change
              ? [{ effective_on: effective.value, amount: change }]
              : undefined,
          ...contributionTarget(shared.value ? target.value : ''),
          account_id,
          name,
          amount,
          currency,
          interval,
          interval_count,
          interval_unit,
          next_due_on,
          counterparty_name: shared.value && target.value ? '' : counterparty_name,
          counterparty_iban: shared.value && target.value ? '' : counterparty_iban,
          ...settings,
          suggestion_id: props.income?.estimate ? props.income.id : undefined,
        },
      })
    } else if (props.contract) {
      await updateContract.mutateAsync({
        id: props.contract.id,
        contract: {
          ...result.input,
          document_recipient_id: transfer.value && accepted.value ? destination.value?.user_id : undefined,
        },
      })
    } else await createContract.mutateAsync(result.input)
    open.value = false
    notify.success(props.income !== undefined ? t('recurring.saved') : t('contracts.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="title"
    :description="
      income !== undefined ? t('recurring.description') : t('contracts.dialog.description', { product })
    "
    :submit-label="income !== undefined || contract ? t('form.save') : t('contracts.add')"
    :busy="saveIncome.isLoading.value || createContract.isLoading.value || updateContract.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="form.name"
      :label="t('contracts.field.name')"
      :error="errors.name"
      :maxlength="100"
      required
    />
    <SelectField
      v-model="form.account_id"
      :label="income !== undefined ? t('recurring.account') : t('contracts.field.account')"
      :options="accountOptions"
      :disabled="!!income"
      :error="errors.account_id"
    />
    <SelectField v-if="space" v-model="category" :label="t('payments.category')" :options="choices" />
    <template v-if="transfer && destination">
      <p v-if="source?.user_id !== session.me?.id" role="alert">{{ t('errors.code.documentManager') }}</p>
      <UiField v-else orientation="horizontal">
        <UiCheckbox :id="transferId" v-model="accepted" />
        <UiFieldLabel :for="transferId">{{
          t('contracts.transferWarning', { manager: destination.name || destination.email })
        }}</UiFieldLabel>
      </UiField>
    </template>
    <SelectField
      v-if="balanceUnits.length > 1"
      v-model="form.currency"
      :label="t('accounts.add.currency')"
      :options="balanceUnits.map(({ currency }) => ({ value: currency, label: currency }))"
    />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField
        v-model="form.amount"
        inputmode="decimal"
        :label="t('contracts.field.amount')"
        :error="errors.amount"
        :maxlength="30"
        required
      />
      <SelectField
        v-model="form.interval"
        :label="t('contracts.field.interval')"
        :options="intervals"
        :error="errors.interval"
      />
    </div>
    <template v-if="form.interval === 'custom'">
      <TextField
        v-model="form.interval_count"
        inputmode="numeric"
        :label="t('contracts.every')"
        :error="errors.interval_count"
        required
      />
      <SelectField v-model="form.interval_unit" :options="units.slice(1)" :label="t('contracts.period')" />
    </template>
    <TextField
      v-model="form.next_due_on"
      type="date"
      :label="target && shared ? t('people.firstDue') : t('contracts.field.nextDue')"
      :error="errors.next_due_on"
      required
    />
    <SelectField
      v-if="income !== undefined && shared && !booking && !income?.estimate"
      v-model="target"
      :label="t('people.target')"
      :hint="t('people.schedule')"
      :options="[{ value: '', label: t('people.generic') }, ...targets]"
    />
    <TextField
      v-if="!target || !shared"
      v-model="form.counterparty_name"
      :label="t('contracts.field.counterparty')"
      :hint="t('contracts.field.counterpartyHint')"
      :maxlength="200"
    />
    <TextField
      v-if="!target || !shared"
      v-model="form.counterparty_iban"
      :label="t('contracts.field.iban')"
      :error="errors.counterparty_iban"
      :maxlength="50"
    />
    <template v-if="income !== undefined && !(shared && target)">
      <div class="grid gap-4 sm:grid-cols-2">
        <TextField v-model="starts" type="date" :label="t('recurring.starts')" />
        <TextField v-model="ends" type="date" :label="t('recurring.ends')" />
      </div>
      <UiButton
        v-for="change in income?.amount_changes"
        :key="change.effective_on"
        type="button"
        variant="outline"
        @click="editChange(change)"
      >
        {{ day(change.effective_on) }} · {{ money(change.amount, form.currency) }}
      </UiButton>
      <div class="grid gap-4 sm:grid-cols-2">
        <TextField v-model="effective" type="date" :required="!!raised" :label="t('recurring.effective')" />
        <TextField
          v-model="raised"
          inputmode="decimal"
          :required="!!effective"
          :label="t('recurring.changed')"
          :error="changeError"
        />
      </div>
    </template>
    <template v-if="income === undefined"
      ><div class="grid gap-4 sm:grid-cols-2">
        <TextField
          v-model="form.notice_count"
          inputmode="numeric"
          :label="t('contracts.field.noticeCount')"
          :hint="t('contracts.field.noticeHint')"
          :error="errors.notice_count"
          :maxlength="3"
        />
        <SelectField v-model="form.notice_unit" :label="t('contracts.field.noticeUnit')" :options="units" />
      </div>
      <TextField
        v-model="form.ends_on"
        type="date"
        :label="t('contracts.field.endsOn')"
        :hint="t('contracts.field.endsOnHint')"
        :error="errors.ends_on"
      />
      <UiField orientation="horizontal">
        <UiCheckbox
          :id="renewsId"
          :model-value="form.renews"
          @update:model-value="form.renews = $event === true"
        />
        <UiFieldLabel :for="renewsId">{{ t('contracts.field.renews') }}</UiFieldLabel>
      </UiField>
      <TextField
        v-if="form.renews"
        v-model="form.renewal_months"
        inputmode="numeric"
        :label="t('contracts.field.renewalMonths')"
        :hint="t('contracts.field.renewalHint')"
        :error="errors.renewal_months"
        :maxlength="3"
        required
      />
      <UiField>
        <UiFieldLabel :for="noteId">{{ t('contracts.field.priceNote') }}</UiFieldLabel>
        <UiTextarea :id="noteId" v-model="form.price_note" :maxlength="1000" />
      </UiField>
      <UiField orientation="horizontal">
        <UiCheckbox
          :id="savingId"
          :model-value="form.saving"
          @update:model-value="form.saving = $event === true"
        />
        <UiFieldLabel :for="savingId">{{ t('contracts.field.saving') }}</UiFieldLabel>
      </UiField>
    </template>
  </FormDialog>
</template>
