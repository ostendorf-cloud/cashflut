<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { CircleMinus, Scale } from '@lucide/vue'

// What the product leaves out, from CONCEPT.md, and what is not proven yet, from docs/02.guides/01.connect-a-bank.md. The keys are written out, so the check for unused keys sees them.
const { t } = useI18n()
const limits = [
  'limits.payments',
  'limits.registration',
  'limits.hosted',
  'limits.currency',
  'limits.securities',
  'limits.mail',
  'limits.tested',
]
</script>

<template>
  <section aria-labelledby="limits" class="section-edge px-4 py-20 sm:px-6 sm:py-28">
    <SectionHeading
      id="limits"
      :eyebrow="t('limits.eyebrow')"
      :icon="Scale"
      :title="t('limits.title', { product })"
    />
    <ul class="mx-auto mt-10 flex max-w-xl flex-col gap-3">
      <li v-for="limit in limits" :key="limit" class="flex gap-3">
        <CircleMinus class="mt-1 size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <span>{{ t(limit, { product }) }}</span>
      </li>
    </ul>
  </section>
</template>
