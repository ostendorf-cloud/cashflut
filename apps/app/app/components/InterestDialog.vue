<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import {
  emptyInterestForm,
  interestFormFromSuggestion,
  interestFormFromTerm,
  interestInput,
  type InterestErrors,
  type InterestKind,
} from '~/utils/interest'

// Adds or changes one interest rate term of a savings account or fixed-term deposit.
const props = defineProps<{
  accountId: string
  kind: InterestKind
  currency: string
  term: Schemas['InterestTerm'] | null
  initialSuggestion: Schemas['InterestSuggestion'] | null
  dialogSuggestion: Schemas['InterestSuggestion'] | null
}>()
const open = defineModel<boolean>('open', { required: true })
const { t, locale } = useI18n()
const { percent } = useFormat()
const notify = useNotify()
const { createInterestTerm, updateInterestTerm } = useMutations()

const form = ref(emptyInterestForm(props.kind, today()))
const confirming = ref(false)
const confirmed = ref(false)
const confirmId = useId()
const attempted = ref(false)
const errors = ref<InterestErrors>({})
const failure = ref<unknown>(null)

watch(open, (value) => {
  if (!value) return
  confirming.value = !!props.initialSuggestion
  confirmed.value = false
  attempted.value = false
  if (props.term) form.value = interestFormFromTerm(locale.value, props.term)
  else if (props.initialSuggestion)
    form.value = interestFormFromSuggestion(locale.value, props.initialSuggestion)
  else form.value = emptyInterestForm(props.kind, today())
  errors.value = {}
  failure.value = null
})

const payoutOptions = computed(() =>
  props.kind === 'savings'
    ? [
        { value: 'monthly', label: t('interest.payout.monthly') },
        { value: 'quarterly', label: t('interest.payout.quarterly') },
        { value: 'yearly', label: t('interest.payout.yearly') },
      ]
    : [
        { value: 'at_end', label: t('interest.payout.atEnd') },
        { value: 'yearly', label: t('interest.payout.yearly') },
      ],
)

const showBaseRate = computed(
  () => props.kind === 'savings' && (!!form.value.ends_on.trim() || !!form.value.amount_limit.trim()),
)

function applySuggestion(suggestion: Schemas['InterestSuggestion']) {
  confirming.value = true
  confirmed.value = false
  attempted.value = false
  form.value = interestFormFromSuggestion(locale.value, suggestion)
  errors.value = {}
}

async function save() {
  attempted.value = true
  if (confirming.value && !confirmed.value) return
  const result = interestInput(locale.value, props.kind, form.value)
  errors.value = result.errors
  failure.value = null
  if (!result.input) return
  try {
    if (props.term) {
      await updateInterestTerm.mutateAsync({
        accountId: props.accountId,
        termId: props.term.id,
        term: result.input,
      })
    } else {
      await createInterestTerm.mutateAsync({ accountId: props.accountId, term: result.input })
    }
    open.value = false
    notify.success(t('interest.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="term ? t('interest.dialog.editTitle') : t('interest.dialog.addTitle')"
    :description="kind === 'savings' ? t('interest.dialog.savingsText') : t('interest.dialog.depositText')"
    :submit-label="term ? t('form.save') : t('interest.add')"
    :busy="createInterestTerm.isLoading.value || updateInterestTerm.isLoading.value"
    :failure="failure"
    @submit="save"
  >
    <div v-if="confirming" class="flex flex-col gap-2">
      <p>{{ t('interest.suggestion.taxHint') }}</p>
      <div class="flex items-center gap-2">
        <UiCheckbox :id="confirmId" v-model="confirmed" :aria-invalid="attempted && !confirmed" /><UiLabel
          :for="confirmId"
          >{{ t('interestTax.confirm') }}</UiLabel
        >
      </div>
      <p v-if="attempted && !confirmed" role="alert">{{ t('interestTax.check') }}</p>
    </div>
    <UiAlert v-else-if="!term && dialogSuggestion" role="status">
      <UiAlertDescription class="flex flex-col gap-2">
        <p>{{ t('interest.suggestion.text', { rate: percent(dialogSuggestion.rate) }) }}</p>
        <p class="text-xs text-muted-foreground">{{ t('interest.suggestion.taxHint') }}</p>
        <div>
          <UiButton
            type="button"
            variant="outline"
            size="sm"
            class="max-md:h-11"
            @click="applySuggestion(dialogSuggestion)"
          >
            {{ t('interest.suggestion.use') }}
          </UiButton>
        </div>
      </UiAlertDescription>
    </UiAlert>
    <TextField
      v-model="form.valid_from"
      type="date"
      :label="kind === 'savings' ? t('interest.field.validFrom') : t('interest.field.start')"
      :error="errors.valid_from"
      required
    />
    <TextField
      v-model="form.rate"
      inputmode="decimal"
      :label="t('interest.field.rate')"
      :hint="t('interest.field.rateHint')"
      :error="errors.rate"
      :maxlength="16"
      required
    />
    <SelectField v-model="form.payout" :label="t('interest.field.payout')" :options="payoutOptions" />
    <TextField
      v-model="form.ends_on"
      type="date"
      :label="kind === 'savings' ? t('interest.field.offerEnds') : t('interest.field.depositEnds')"
      :hint="kind === 'savings' ? t('interest.field.offerEndsHint') : t('interest.field.depositEndsHint')"
      :error="errors.ends_on"
      :required="kind === 'fixed_term'"
    />
    <TextField
      v-if="kind === 'savings'"
      v-model="form.amount_limit"
      inputmode="decimal"
      :label="t('interest.field.amountLimit', { currency })"
      :hint="t('interest.field.amountLimitHint')"
      :error="errors.amount_limit"
      :maxlength="30"
    />
    <TextField
      v-if="showBaseRate"
      v-model="form.base_rate"
      inputmode="decimal"
      :label="t('interest.field.baseRate')"
      :hint="t('interest.field.baseRateHint')"
      :error="errors.base_rate"
      :maxlength="16"
    />
  </FormDialog>
</template>
