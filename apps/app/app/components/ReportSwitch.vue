<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{ label: string; options: { value: string; label: string }[] }>()
const model = defineModel<string>({ required: true })
</script>
<template>
  <div role="group" :aria-label="label" class="inline-flex max-w-full flex-wrap rounded-lg border p-0.5">
    <UiButton
      v-for="option in options"
      :key="option.value"
      variant="ghost"
      size="sm"
      class="max-md:h-11"
      :class="model === option.value && 'bg-muted font-semibold'"
      :aria-pressed="model === option.value"
      @click="model = option.value"
      >{{ option.label }}</UiButton
    >
  </div>
</template>
