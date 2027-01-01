<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
const props = defineProps<{ spaceId: string; recipient: string }>()
const { t } = useI18n()
const area = useRepaymentArea()
const payer = ref('')
const preview = useRepaymentPreview()
const { save, busy, failure } = useRepaymentAction()
const input = computed(() => ({
  space_id: props.spaceId,
  recipient: props.recipient.trim(),
  payer: payer.value.trim(),
}))
const count = ref<number>()
const textOf = useErrorText()
watch(input, () => {
  count.value = undefined
})
async function inspect() {
  const current = input.value
  try {
    const result = await preview.mutateAsync(current)
    if (input.value === current) count.value = result.count
  } catch (error) {
    failure.value = textOf(error)
  }
}
async function apply() {
  if (await save({ kind: 'rule', input: input.value })) payer.value = ''
}
</script>
<template>
  <UiCollapsible v-if="recipient.trim()" class="grid min-w-0 gap-4">
    <UiCollapsibleTrigger
      class="flex min-h-6 items-center gap-2 text-left text-sm font-semibold text-muted-foreground max-md:min-h-11 [&[data-state=open]>svg]:rotate-90"
    >
      <ChevronRight class="size-4 shrink-0" aria-hidden="true" />
      <span class="min-w-0 wrap-anywhere">{{ t('repayment.rule', { recipient }) }}</span>
    </UiCollapsibleTrigger>
    <UiCollapsibleContent class="grid min-w-0 gap-3">
      <p class="text-sm text-muted-foreground">{{ t('repayment.ruleHint', { area: area(spaceId) }) }}</p>
      <TextField v-model="payer" :label="t('repayment.payer')" :maxlength="200" />
      <p v-if="failure" role="alert">{{ failure }}</p>
      <UiButton
        type="button"
        variant="outline"
        class="max-md:h-11"
        :disabled="!payer.trim() || preview.isLoading.value"
        @click="inspect"
        >{{ t('repayment.preview') }}</UiButton
      >
      <p v-if="count !== undefined" role="status">{{ t('repayment.matches', { count }) }}</p>
      <UiButton
        v-if="count !== undefined"
        type="button"
        class="max-md:h-11"
        :disabled="busy"
        @click="apply"
        >{{ t('repayment.saveRule') }}</UiButton
      >
    </UiCollapsibleContent>
  </UiCollapsible>
</template>
