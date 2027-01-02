<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronLeft, ChevronRight } from '@lucide/vue'

// The chosen month between the buttons for the one before and after it. It stops at the running one.
// `text` names the days of a period that is no calendar month.
defineProps<{ month: string; running: string; text?: string }>()
const emit = defineEmits<{ change: [month: string] }>()
const { t } = useI18n()
const { monthName } = useFormat()
</script>

<template>
  <div class="flex items-center rounded-lg border text-sm">
    <UiButton
      variant="ghost"
      size="icon"
      class="max-md:size-11"
      :aria-label="text ? t('statistics.filter.previousPeriod') : t('statistics.filter.previousMonth')"
      @click="emit('change', addMonths(month, -1))"
    >
      <ChevronLeft aria-hidden="true" />
    </UiButton>
    <!-- `aria-live` would stay readable behind an open dialog. The role has no such exception. -->
    <p class="min-w-0 flex-1 text-center font-medium" role="status" aria-atomic="false">
      <span class="sr-only">{{ text ? t('reports.period') : t('statistics.filter.month') }}: </span
      >{{ text ?? monthName(month) }}
    </p>
    <UiButton
      variant="ghost"
      size="icon"
      class="max-md:size-11"
      :aria-label="text ? t('statistics.filter.nextPeriod') : t('statistics.filter.nextMonth')"
      :disabled="month >= running"
      @click="emit('change', addMonths(month, 1))"
    >
      <ChevronRight aria-hidden="true" />
    </UiButton>
  </div>
</template>
