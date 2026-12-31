<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{ tone: ReportColor }>()
</script>
<template>
  <span
    aria-hidden="true"
    class="inline-flex size-10 shrink-0 items-center justify-center rounded-lg"
    :style="{
      color: reportColor(tone),
      backgroundColor: 'color-mix(in oklab, currentColor 12%, transparent)',
    }"
  >
    <slot />
  </span>
</template>
