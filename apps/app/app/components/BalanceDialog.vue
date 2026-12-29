<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account } from '@cashflut/api-client'

// Sets what an account holds today. `missing` selects the currency to send with the balance.
const props = defineProps<{ account: Account; missing?: string }>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const notify = useNotify()
const { setBalance } = useMutations()

const amount = ref('')
const amountError = ref<string>()
const currency = ref('')
const currencyError = ref<string>()
// The currency is a guess until the bank names one.
const asksCurrency = computed(() => !!props.missing && !!props.account.currency_defaulted)
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  amount.value = ''
  amountError.value = undefined
  currency.value = props.missing ?? ''
  currencyError.value = undefined
  failure.value = null
})

async function save() {
  const value = parseEnteredAmount(locale.value, amount.value, { negative: true })
  amountError.value = value === null ? messageKey('accounts.add.balanceInvalid') : undefined
  const unit = currency.value.trim().toUpperCase()
  currencyError.value =
    props.missing && (!/^[A-Z]{3}$/.test(unit) || unit === 'XXX')
      ? messageKey('accounts.add.currencyInvalid')
      : undefined
  if (value === null || currencyError.value) return
  failure.value = null
  try {
    await setBalance.mutateAsync({
      id: props.account.id,
      balance: { amount: value, date: today(), ...(props.missing ? { currency: unit } : {}) },
    })
    open.value = false
    notify.success(t('account.setBalance.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="t('account.setBalance.action')"
    :description="
      missing && account.connected
        ? t('account.setBalance.missing', { currency: missing })
        : t('account.setBalance.description')
    "
    :submit-label="t('form.save')"
    :busy="setBalance.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <TextField
      v-model="amount"
      :label="t('accounts.add.balance')"
      :hint="t('accounts.add.balanceHint')"
      :error="amountError"
      :maxlength="30"
      required
    />
    <TextField
      v-if="asksCurrency"
      v-model="currency"
      :label="t('accounts.add.currency')"
      :hint="t('accounts.add.currencyHint')"
      :error="currencyError"
      :maxlength="3"
      required
    />
  </FormDialog>
</template>
