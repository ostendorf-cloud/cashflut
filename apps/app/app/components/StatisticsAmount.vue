<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A figure that opens the list behind it. The label names the figure for a screen reader, because
// the amount alone does not. Without an address there are no bookings to open, and the link is off.
defineProps<{ to: string | null; label?: string }>()
</script>

<template>
  <span v-if="!to" role="link" aria-disabled="true" :aria-label="label"><slot /></span>
  <NuxtLink
    v-else
    :to="to"
    :aria-label="label"
    class="inline-flex max-w-full wrap-anywhere min-h-6 items-center tabular-nums hover:text-primary max-md:min-h-11"
  >
    <slot />
  </NuxtLink>
</template>
