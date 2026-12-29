<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const props = defineProps<{ amount: string; currency: string; transfer?: boolean; expense?: boolean }>()
const { signedMoney } = useFormat()
const value = computed(() =>
  props.expense && !props.amount.startsWith('-') ? '-' + props.amount : props.amount,
)
const tone = computed(() => {
  if (props.transfer || sameAmount(value.value, '0')) return 'text-foreground'
  return value.value.startsWith('-') ? 'text-(color:--payment-out)' : 'text-(color:--payment-in)'
})
</script>
<template>
  <span class="tabular-nums" :class="tone">{{ signedMoney(value, currency) }}</span>
</template>
