<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// A line of the overview that counts payments still to come. It opens them at the side.
defineProps<{ title: string; lines: Schemas['OverviewLine'][]; view: StatisticsView }>()
const { t } = useI18n()
</script>

<template>
  <CustomDetailPanel :title="title" :description="t('overview.openHint')" :close-label="t('dialog.close')">
    <template #trigger>
      <button
        type="button"
        class="flex w-full items-center justify-between gap-3 py-2 text-left hover:underline max-md:min-h-11"
      >
        <slot />
      </button>
    </template>
    <slot name="booked" />
    <ul class="divide-y">
      <li v-for="(line, index) in lines" :key="index" :data-layout-record="`${line.target_id} ${line.due}`">
        <PaymentLink :line="line" :view="view" />
      </li>
    </ul>
  </CustomDetailPanel>
</template>
