<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { House } from '@lucide/vue'
import type { PaymentRow } from '~/utils/recurring'
const props = defineProps<{ item: PaymentRow; documents: boolean; compact: boolean; share?: string }>()
defineEmits<{ edit: [part: PaymentRow]; remove: [part: PaymentRow]; files: [part: PaymentRow] }>()
const { t } = useI18n()
const { signedMoney, money, schedule, day } = useFormat()
const income = computed(() => props.item.direction === 'income')
const categories = useCategories()
const category = computed(() =>
  props.item.category_id ? categories.name(props.item.category_id) : t('recurring.unsorted'),
)
const initials = computed(() => props.item.name.trim().slice(0, 2).toUpperCase())
const monthly = computed(() =>
  props.share && props.item.interval === 'monthly'
    ? t('counting.original', { amount: money(props.item.full_amount, props.item.currency) })
    : props.item.monthly
      ? t('recurring.average', {
          amount: money(
            props.item.monthly_eur ?? props.item.monthly,
            props.item.monthly_eur ? 'EUR' : props.item.currency,
          ),
        })
      : undefined,
)
const due = computed(() => (income.value ? t('recurring.expected') : t('recurring.sort.next')))
const percentage = computed(() =>
  props.share ? t('counting.percentage', { percent: props.share }) : undefined,
)
const notice = computed(() => {
  const { contract } = props.item
  return contract?.cancel_by && !contract.ended
    ? t('contracts.cancelBy', { date: day(contract.cancel_by) })
    : undefined
})
const badge = computed(() => [percentage.value, notice.value].filter(Boolean).join(' · ') || undefined)
const subtitle = computed(() => {
  const item = props.item
  if (item.household_destination_id) return t('counting.transfers')
  if (item.user_id || item.person_id) return item.account
  return [item.account, category.value, item.saving ? t('contracts.saving') : ''].filter(Boolean).join(' · ')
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
        :data-badge="badge"
        :aria-label="notice ? [item.name, percentage].filter(Boolean).join(' ') : undefined"
        :aria-description="notice"
        class="max-md:px-3 max-md:[&>svg]:hidden max-md:[&>div.text-right]:max-w-24"
        :subtitle="subtitle"
        :tone="income ? 'income' : undefined"
        :columns="
          compact
            ? []
            : [
                { label: t('contracts.field.interval'), value: schedule(item) },
                ...(item.next_due_on ? [{ label: due, value: due + ' ' + day(item.next_due_on) }] : []),
              ]
        "
        :amount="
          signedMoney(
            (income ? '' : '-') + (item.amount_eur ?? item.amount),
            item.amount_eur ? 'EUR' : item.currency,
          )
        "
        :state="monthly"
      >
        <template #mark>
          <CustomMark
            v-if="item.household_destination_id"
            tone="green"
            :color-key="item.household_destination_id"
            ><House class="size-5"
          /></CustomMark>
          <CategoryMark
            v-else-if="categories.mark(item.category_id)"
            :mark="categories.mark(item.category_id)"
          />
          <CustomMark v-else :color-key="item.id" :initials="initials" />
        </template>
      </CustomDetailRow>
    </template>
    <template #mark>
      <CustomMark v-if="item.household_destination_id" tone="green" :color-key="item.household_destination_id"
        ><House class="size-5"
      /></CustomMark>
      <CategoryMark v-else-if="categories.mark(item.category_id)" :mark="categories.mark(item.category_id)" />
      <CustomMark v-else :color-key="item.id" :initials="initials" />
    </template>
    <template #default="{ close }">
      <template v-for="part in item.parts ?? [item]" :key="part.id">
        <h3 v-if="item.parts && income" class="font-semibold">{{ part.name }} · {{ part.account }}</h3>
        <RecurringPanel
          :item="part"
          :documents="documents"
          @edit="
            () => {
              close()
              $emit('edit', part)
            }
          "
          @remove="
            () => {
              close()
              $emit('remove', part)
            }
          "
          @files="
            () => {
              close()
              $emit('files', part)
            }
          "
        />
      </template>
    </template>
  </CustomDetailPanel>
</template>

<style scoped>
:deep(button[data-badge]) {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.375rem;
}
:deep(button[data-badge])::before {
  content: attr(data-badge);
  font-weight: 400;
  order: 1;
  border: 1px solid var(--border);
  border-radius: 9999px;
  padding-inline: 0.5rem;
  color: var(--muted-foreground);
  font-size: 0.75rem;
}
</style>
