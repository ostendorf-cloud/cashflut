<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { PaymentRow } from '~/utils/recurring'
const props = defineProps<{ item: PaymentRow; documents: boolean; compact: boolean }>()
defineEmits<{ edit: []; remove: []; files: [] }>()
const { t } = useI18n()
const { signedMoney, money, schedule, day } = useFormat()
const income = computed(() => props.item.direction === 'income')
const categories = useCategories()
const category = computed(() =>
  props.item.category_id ? categories.name(props.item.category_id) : t('recurring.unsorted'),
)
const initials = computed(() => props.item.name.trim().slice(0, 2).toUpperCase())
const monthly = computed(() =>
  props.item.monthly
    ? t('recurring.average', { amount: money(props.item.monthly, props.item.currency) })
    : undefined,
)
const due = computed(() => (income.value ? t('recurring.expected') : t('recurring.sort.next')))
const subtitle = computed(() => {
  const item = props.item
  if (item.household_destination_id) return t('counting.transfers')
  return [
    item.account,
    category.value,
    item.saving ? t('contracts.saving') : '',
    item.contract?.cancel_by && !item.contract.ended
      ? t('contracts.cancelBy', { date: day(item.contract.cancel_by) })
      : '',
  ]
    .filter(Boolean)
    .join(' · ')
})
</script>
<template>
  <CustomDetailPanel
    :title="item.name"
    :description="subtitle"
    :address="{ key: 'payment', value: item.id }"
    :close-label="t('dialog.close')"
  >
    <template #trigger>
      <CustomDetailRow
        :title="item.name"
        :subtitle="subtitle"
        :tone="income ? 'income' : undefined"
        :columns="[
          { label: t('contracts.field.interval'), value: schedule(item) },
          ...(item.next_due_on
            ? [{ label: due, value: (compact ? '' : due + ' ') + day(item.next_due_on) }]
            : []),
          ...(compact && monthly ? [{ label: '', value: monthly }] : []),
        ]"
        :amount="signedMoney((income ? '' : '-') + item.amount, item.currency)"
        :state="compact ? undefined : monthly"
      >
        <template #mark>
          <CategoryMark v-if="categories.mark(item.category_id)" :mark="categories.mark(item.category_id)" />
          <CustomMark v-else :color-key="item.id" :initials="initials" />
        </template>
      </CustomDetailRow>
    </template>
    <template #mark>
      <CategoryMark v-if="categories.mark(item.category_id)" :mark="categories.mark(item.category_id)" />
      <CustomMark v-else :color-key="item.id" :initials="initials" />
    </template>
    <template #default="{ close }">
      <RecurringPanel
        :item="item"
        :documents="documents"
        @edit="
          () => {
            close()
            $emit('edit')
          }
        "
        @remove="
          () => {
            close()
            $emit('remove')
          }
        "
        @files="
          () => {
            close()
            $emit('files')
          }
        "
      />
    </template>
  </CustomDetailPanel>
</template>
