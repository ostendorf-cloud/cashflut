<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The bar of a list, as long as its percentage of the longest one. The amount beside it says the
// value, so the bar is decoration.
defineProps<{ tone?: ReportTone; fill?: string; length: number; color?: string }>()
</script>

<template>
  <svg class="h-2 w-full overflow-hidden rounded-full" aria-hidden="true">
    <rect width="100%" height="100%" class="fill-muted" />
    <rect
      :width="`${length}%`"
      height="100%"
      :fill="
        fill ??
        (tone ? 'var(--mark-' + tone + ')' : color ? 'var(--category-' + color + '-fill)' : 'var(--chart-1)')
      "
    />
  </svg>
</template>
