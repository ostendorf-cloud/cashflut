<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'
const props = defineProps<{ space?: string; currency?: string; direction?: 'income' | 'cost' }>()
const selected = defineModel<Transaction | null>({ required: true })
const { t } = useI18n()
const { day, signedMoney } = useFormat()
const { titleOf } = useTitle()
const list = useTransactionsQuery(() => ({ ...noFilters, space_id: props.space ?? '' }))
const rows = computed(
  () =>
    list.data.value?.pages
      .flatMap((page) => page.items)
      .filter(
        (row) =>
          (!props.currency || row.currency === props.currency) &&
          (props.direction === undefined || (props.direction === 'income') !== isNegative(row.amount)),
      ) ?? [],
)
const options = computed(() => [
  { value: '', label: t('payments.select') },
  ...[
    ...(selected.value && !rows.value.some((row) => row.id === selected.value?.id) ? [selected.value] : []),
    ...rows.value,
  ].map((row) => ({
    value: row.id,
    label: [
      titleOf(row),
      day(row.booking_date),
      signedMoney(row.amount, row.currency),
      row.account_name,
    ].join(' · '),
  })),
])
const key = computed({
  get: () => selected.value?.id ?? '',
  set: (v: string) => {
    selected.value = rows.value.find((row) => row.id === v) ?? null
  },
})
</script>
<template>
  <p v-if="list.isLoading.value" role="status">{{ t('states.loading') }}</p>
  <div v-if="list.error.value" role="alert">
    {{ t('transactions.failed') }}
    <UiButton variant="outline" @click="list.refetch()">{{ t('states.error.retry') }}</UiButton>
  </div>
  <SelectField v-if="rows.length" v-model="key" :label="t('payments.booking')" :options="options" />
  <p v-else-if="!list.isLoading.value">{{ t('payments.noBookings') }}</p>
  <UiButton
    v-if="list.hasNextPage.value"
    variant="outline"
    :disabled="list.isLoading.value"
    @click="list.loadNextPage()"
    >{{ t('transactions.more') }}</UiButton
  >
</template>
