<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { TriangleAlert } from '@lucide/vue'
import type { Valuation } from '@cashflut/api-client'

// Says in a row that the value of a depot is old. A fresh value needs no words.
defineProps<{ valuation?: Valuation }>()
const { t } = useI18n()
</script>

<template>
  <p
    v-if="valuation?.availability === 'stale'"
    class="flex items-center gap-1.5 text-xs text-muted-foreground"
  >
    <TriangleAlert class="size-4 shrink-0" aria-hidden="true" />
    {{ t('valuation.stale') }}
  </p>
</template>
