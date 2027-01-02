<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import type { Category } from '@cashflut/api-client'
defineProps<{ mark?: Pick<Category, 'icon' | 'color'>; title: string; detail: string }>()
</script>
<template>
  <span class="flex items-center gap-3 py-3">
    <slot name="mark"><CategoryMark large :mark="mark ?? {}" /></slot
    ><span class="min-w-0 flex-1 wrap-anywhere"
      ><span class="block font-medium">{{ title }}</span>
      <span class="block text-sm text-muted-foreground">{{ detail }}</span></span
    ><ChevronRight aria-hidden="true" class="size-4 text-muted-foreground" />
  </span>
</template>
