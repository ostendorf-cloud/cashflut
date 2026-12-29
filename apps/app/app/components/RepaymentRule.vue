<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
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
  <details v-if="recipient.trim()" class="grid gap-2">
    <summary class="cursor-pointer">{{ t('repayment.rule', { recipient }) }}</summary>
    <p>{{ t('repayment.ruleHint', { area: area(spaceId) }) }}</p>
    <TextField v-model="payer" :label="t('repayment.payer')" :maxlength="200" />
    <p v-if="failure" role="alert">{{ failure }}</p>
    <UiButton
      type="button"
      variant="outline"
      :disabled="!payer.trim() || preview.isLoading.value"
      @click="inspect"
      >{{ t('repayment.preview') }}</UiButton
    >
    <p v-if="count !== undefined" role="status">{{ t('repayment.matches', { count }) }}</p>
    <UiButton v-if="count !== undefined" type="button" :disabled="busy" @click="apply">{{
      t('repayment.saveRule')
    }}</UiButton>
  </details>
</template>
