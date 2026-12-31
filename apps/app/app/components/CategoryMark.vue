<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Category } from '@cashflut/api-client'
defineProps<{ mark?: Pick<Category, 'icon' | 'color'> }>()
</script>
<template>
  <span
    v-if="mark"
    :data-category-icon="mark.icon ?? 'tag'"
    aria-hidden="true"
    class="inline-flex size-8 shrink-0 items-center justify-center rounded-lg align-middle"
    :style="{
      color: 'var(--category-' + (mark.color ?? 'slate') + ')',
      backgroundColor: 'var(--category-' + (mark.color ?? 'slate') + '-background)',
    }"
  >
    <component :is="categoryIcons[mark.icon ?? 'tag']" class="size-4" />
  </span>
</template>
