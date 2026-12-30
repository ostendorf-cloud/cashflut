<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction, Account } from '@cashflut/api-client'
const props = defineProps<{ booking: Transaction; accounts: Account[]; target?: string }>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money, day } = useFormat()
const notify = useNotify()
const session = useSessionStore()
const categories = useCategories()
const income = computed(() => !isNegative(props.booking.amount))
const eligible = computed(
  () =>
    !sameAmount(props.booking.amount, '0') &&
    !categories.items.value.some(
      (c) => c.id === props.booking.category_id && ['transfer', 'contribution'].includes(c.kind),
    ),
)
const link = computed(() => props.booking.recurring_link)
const opened = ref(!!props.target)
const creating = ref(false)
const options = usePaymentOptions(
  () => props.booking.id,
  () => opened.value && eligible.value,
)
const selected = ref(props.target ?? link.value?.target_id ?? '')
const candidates = computed(() => options.data.value?.items ?? [])
const candidate = computed(() => candidates.value.find((c) => c.id === selected.value))
const inSpace = computed(() => props.accounts.filter((a) => a.space.id === props.booking.space_id))
function manager(account?: string) {
  return inSpace.value.find((a) => a.id === account)?.managed_by
}
const from = computed(() => manager(candidate.value?.account_id))
const to = computed(() => manager(props.booking.account_id))
const choices = computed(() => [
  { value: '', label: t('payments.choose') },
  ...candidates.value.map((c) => ({
    value: c.id,
    label: [
      c.name,
      inSpace.value.find((a) => a.id === c.account_id)?.name,
      money(c.amount, props.booking.currency),
      day(c.due_on),
      c.matches ? t('payments.match') : '',
    ]
      .filter(Boolean)
      .join(' · '),
  })),
])
const mode = ref('once')
const due = ref('')
const accepted = ref(false)
const ackId = useId()
const move = computed(
  () =>
    !income.value &&
    mode.value === 'future' &&
    !!candidate.value &&
    from.value?.user_id !== to.value?.user_id,
)
const docs = useDocumentCountQuery(() =>
  move.value && candidate.value ? { contract_id: candidate.value.id } : null,
)
const warning = computed(() => move.value && !!docs.data.value?.documents)
watch(
  candidate,
  (c) => {
    due.value =
      link.value?.active && link.value.explicit && link.value.target_id === c?.id && link.value?.due_on
        ? link.value.due_on
        : (c?.due_on ?? '')
    mode.value = 'once'
  },
  { immediate: true },
)
watch([selected, mode, () => to.value?.user_id, () => from.value?.user_id], () => {
  accepted.value = false
})
const { choosePayment } = useMutations()
async function save(remove = false) {
  const future = mode.value === 'future'
  try {
    await choosePayment.mutateAsync({
      id: props.booking.id,
      choice: remove
        ? { future: false }
        : {
            target_id: selected.value,
            future,
            due_on: future ? undefined : due.value,
            document_recipient_id: warning.value && accepted.value ? to.value?.user_id : undefined,
          },
    })
    notify.success(t('payments.saved'))
    opened.value = false
    emit('saved')
  } catch (e) {
    notify.failure(e)
  }
}
</script>
<template>
  <section v-if="eligible || link" class="grid min-w-0 gap-3 rounded-lg border p-4">
    <h2 class="font-semibold">{{ income ? t('payments.income') : t('payments.cost') }}</h2>
    <template v-if="link && !target">
      <NuxtLink
        v-if="link.target_id && !link.history_unavailable"
        class="wrap-anywhere underline"
        :to="localePath('/payments/' + link.target_id)"
        >{{ link.name }}</NuxtLink
      >
      <p v-else-if="link.name" class="wrap-anywhere">{{ link.name }}</p>
      <p v-if="link.reason" role="status">
        {{
          link.reason === 'removed'
            ? t('payments.removed')
            : link.reason === 'currency'
              ? t('payments.currency')
              : t('payments.ineligible')
        }}
      </p>
      <p v-else-if="link.due_on">{{ t('payments.paid', { date: day(link.due_on) }) }}</p>
    </template>
    <div v-if="!target" class="flex flex-wrap gap-2">
      <UiButton v-if="eligible" variant="outline" :aria-expanded="opened" @click="opened = !opened">{{
        link?.target_id ? t('payments.move') : t('payments.assign')
      }}</UiButton>
      <UiButton
        v-if="link?.target_id"
        variant="ghost"
        :disabled="choosePayment.isLoading.value"
        @click="save(true)"
        >{{ t('payments.remove') }}</UiButton
      >
    </div>
    <template v-if="opened">
      <p v-if="options.isLoading.value" role="status">{{ t('states.loading') }}</p>
      <div v-else-if="options.error.value" role="alert">
        {{ t('transactions.failed') }}
        <UiButton @click="options.refetch()">{{ t('states.error.retry') }}</UiButton>
      </div>
      <template v-else-if="options.data.value">
        <SelectField
          v-if="!target && candidates.length"
          v-model="selected"
          :label="income ? t('payments.income') : t('payments.cost')"
          :options="choices"
        />
        <p v-else-if="!candidate">{{ t('payments.none') }}</p>
        <template v-if="candidate">
          <strong v-if="target">{{ candidate.name }}</strong>
          <SelectField
            v-model="mode"
            :label="t('payments.pattern')"
            :options="[
              { value: 'once', label: t('payments.once') },
              { value: 'future', label: t('payments.future') },
            ]"
          />
          <TextField
            v-if="mode === 'once'"
            v-model="due"
            type="date"
            :label="t('payments.due')"
            :hint="t('payments.dueHelp')"
            required
          />
          <p v-else>{{ t('payments.switch', { date: day(booking.booking_date) }) }}</p>
          <template v-if="warning && to">
            <p v-if="from?.user_id !== session.me?.id" role="alert">{{ t('errors.code.documentManager') }}</p>
            <UiField v-else orientation="horizontal"
              ><UiCheckbox :id="ackId" v-model="accepted" /><UiFieldLabel :for="ackId">{{
                t('contracts.transferWarning', { manager: to.name || to.email })
              }}</UiFieldLabel></UiField
            >
          </template>
          <UiButton
            :disabled="choosePayment.isLoading.value || (mode === 'once' && !due) || (warning && !accepted)"
            @click="save()"
            >{{ t('payments.save') }}</UiButton
          >
        </template>
        <UiButton v-if="!target" variant="outline" @click="creating = true">{{
          income ? t('payments.createIncome') : t('payments.createCost')
        }}</UiButton>
      </template>
    </template>
    <ContractDialog
      v-model:open="creating"
      :accounts="inSpace"
      :contract="null"
      :suggestion="null"
      :income="income ? null : undefined"
      :booking="booking"
      :detected="options.data.value?.interval"
    />
  </section>
  <p v-else-if="target">{{ t('payments.ineligible') }}</p>
</template>
