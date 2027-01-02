<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts" generic="T extends string | boolean">
/** `fill` gives every option the same share of the whole width. */
defineProps<{ label: string; options: { value: T; label: string }[]; modelValue?: T; fill?: boolean }>()
defineEmits<{ 'update:modelValue': [value: T] }>()
</script>
<template>
  <div
    role="group"
    :aria-label="label"
    class="max-w-full rounded-xl bg-muted p-1"
    :class="fill ? 'grid auto-cols-fr grid-flow-col' : 'inline-flex w-fit flex-wrap'"
  >
    <UiButton
      v-for="option in options"
      :key="String(option.value)"
      type="button"
      variant="ghost"
      class="h-auto min-h-9 min-w-0 px-3 whitespace-normal text-muted-foreground aria-pressed:bg-card aria-pressed:font-semibold aria-pressed:text-foreground aria-pressed:shadow-sm max-md:min-h-11 max-md:px-2"
      :aria-pressed="modelValue === option.value"
      @click="$emit('update:modelValue', option.value)"
      >{{ option.label }}</UiButton
    >
  </div>
</template>
