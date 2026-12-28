<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { TriangleAlert } from '@lucide/vue'
import type { Valuation } from '@cashflut/api-client'

// Where the value of a depot comes from. The times of Cashflut, of Parqet and of the prices are
// three different things and stand apart.
defineProps<{ valuation: Valuation }>()
const { t } = useI18n()
const { dateTime } = useFormat()
</script>

<template>
  <div class="flex flex-col gap-3 text-sm">
    <ul v-if="valuation.stale_reasons.length > 0" class="flex flex-col gap-2 rounded-md border p-3">
      <li v-for="reason in valuation.stale_reasons" :key="reason" class="flex items-start gap-2">
        <TriangleAlert class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
        {{ t(staleReasonKey(reason), { product }) }}
      </li>
    </ul>
    <dl class="grid gap-x-6 gap-y-1 sm:grid-cols-[9rem_1fr]">
      <template v-if="valuation.fetched_at">
        <dt class="text-muted-foreground">{{ t('valuation.fetched') }}</dt>
        <dd>{{ dateTime(valuation.fetched_at) }}</dd>
      </template>
      <dt class="text-muted-foreground">{{ t('valuation.broker') }}</dt>
      <dd>
        {{ valuation.broker_read_at ? dateTime(valuation.broker_read_at) : t('valuation.brokerUnknown') }}
      </dd>
      <dt class="text-muted-foreground">{{ t('valuation.quoted') }}</dt>
      <dd>{{ valuation.quoted_at ? dateTime(valuation.quoted_at) : t('valuation.quotedUnknown') }}</dd>
    </dl>
    <p class="text-muted-foreground">
      {{ valuation.linked ? t('valuation.refresh', { product }) : t('valuation.ended') }}
    </p>
  </div>
</template>
