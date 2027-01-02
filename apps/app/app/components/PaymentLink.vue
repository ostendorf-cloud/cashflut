<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// A payment that is still to come. It opens its contract or its income.
const props = defineProps<{ line: Schemas['OverviewLine']; view: StatisticsView }>()
const { t } = useI18n()
const localePath = useLocalePath()
const { nearbyInWords, signedMoney } = useFormat()
const accounts = useAccountsQuery()
const view = computed(() =>
  accounts.data.value?.items.find((account) => account.id === props.line.account_id)?.space.kind ===
  'household'
    ? 'household'
    : props.view,
)
// The marks of the contracts page: the category, else the letters of the name.
const categories = useCategories()
const mark = computed(() => {
  const known = categories.mark(props.line.category_id)
  if (known) return known
  return props.line.kind === 'income' || props.line.kind === 'estimate'
    ? ({ icon: 'banknote', color: 'green' } as const)
    : undefined
})
</script>

<template>
  <NuxtLink
    class="flex items-center gap-3 py-2.5 wrap-anywhere"
    :to="
      localePath({
        path: '/contracts',
        query: { view, account_id: line.account_id, payment: line.target_id },
      })
    "
  >
    <CategoryMark v-if="mark" large :mark="mark" />
    <CustomMark
      v-else
      class="size-9! rounded-[9px]!"
      :color-key="line.target_id ?? line.name"
      :initials="line.name.trim().slice(0, 2).toUpperCase()"
    />
    <span class="min-w-0 flex-1">
      <span class="block font-semibold">{{ line.name }}</span>
      <span class="block text-sm text-muted-foreground">
        <span v-if="line.due" class="inline-block first-letter:uppercase">{{ nearbyInWords(line.due) }}</span>
        <strong v-if="line.late"> · {{ t('people.late') }}</strong>
        <template v-if="line.kind === 'estimate'"> · {{ t('overview.kind.estimate') }}</template>
      </span>
    </span>
    <span class="text-right">
      <SignedAmount v-if="line.amount" :amount="line.amount" :currency="line.currency" />
      <small v-if="line.original_amount && line.original_currency" class="block text-muted-foreground">{{
        signedMoney(line.original_amount, line.original_currency)
      }}</small>
    </span>
  </NuxtLink>
</template>
