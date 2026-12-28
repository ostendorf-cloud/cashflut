<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A labeled select with a hint and the error of its field. The error is a message key. It is the
// native select, because the other one writes a style element at run time, which the policy of the
// app forbids. A wrong choice keeps the color of text: the error color is too faint on it in dark mode.
const props = defineProps<{
  label: string
  options: { value: string; label: string; disabled?: boolean }[]
  hint?: string
  error?: string
  disabled?: boolean
}>()

const model = defineModel<string>({ required: true })
const { t } = useI18n()
const id = useId()
const describedBy = computed(
  () =>
    [props.hint ? `${id}-hint` : '', props.error ? `${id}-error` : ''].filter(Boolean).join(' ') || undefined,
)
</script>

<template>
  <UiField :data-invalid="!!error">
    <UiFieldLabel :for="id">{{ label }}</UiFieldLabel>
    <UiNativeSelect
      :id="id"
      v-model="model"
      class="w-full text-foreground max-md:h-11"
      :disabled="disabled"
      :aria-invalid="!!error"
      :aria-describedby="describedBy"
    >
      <UiNativeSelectOption
        v-for="option in options"
        :key="option.value"
        :value="option.value"
        :disabled="option.disabled"
      >
        {{ option.label }}
      </UiNativeSelectOption>
    </UiNativeSelect>
    <UiFieldDescription v-if="hint" :id="`${id}-hint`">{{ hint }}</UiFieldDescription>
    <UiFieldError v-if="error" :id="`${id}-error`" :errors="[t(error)]" />
  </UiField>
</template>
