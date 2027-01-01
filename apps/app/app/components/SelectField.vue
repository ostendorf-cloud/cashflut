<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{
  label: string
  options: { value: string; label: string; disabled?: boolean }[]
  hint?: string
  error?: string
  disabled?: boolean
}>()

const model = defineModel<string>({ required: true })
const { t } = useI18n()
</script>

<template>
  <CustomSelect
    v-model="model"
    class="max-w-[45rem]"
    :label="label"
    :options="options"
    :hint="hint"
    :error="error ? t(error) : undefined"
    :disabled="disabled"
    :search-label="t('selectField.search')"
    :empty-text="t('selectField.empty')"
  />
</template>
