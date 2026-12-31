<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Category } from '@cashflut/api-client'
defineProps<{ large?: boolean; mark?: Pick<Category, 'icon' | 'color'> }>()
</script>
<template>
  <span
    v-if="mark"
    :data-category-icon="mark.icon ?? 'tag'"
    aria-hidden="true"
    class="inline-flex shrink-0 items-center justify-center align-middle"
    :class="large ? 'size-9 rounded-[9px]' : 'size-8 rounded-lg'"
    :style="{
      color: 'var(--category-' + (mark.color ?? 'slate') + ')',
      backgroundColor: 'var(--category-' + (mark.color ?? 'slate') + '-background)',
    }"
  >
    <component :is="categoryIcons[mark.icon ?? 'tag']" :class="large ? 'size-[18px]' : 'size-4'" />
  </span>
</template>
