<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import {
  Bell,
  FileInput,
  Landmark,
  Layers,
  ReceiptText,
  LineChart,
  ListTree,
  PiggyBank,
  Repeat,
  Sparkles,
  Users,
} from '@lucide/vue'

// What the product does. The keys are written out, so the check for unused keys sees them.
const { t } = useI18n()
const features = [
  { icon: Landmark, title: 'features.banks.title', text: 'features.banks.text' },
  { icon: FileInput, title: 'features.import.title', text: 'features.import.text' },
  { icon: Users, title: 'features.household.title', text: 'features.household.text' },
  { icon: ListTree, title: 'features.categories.title', text: 'features.categories.text' },
  { icon: Repeat, title: 'features.contracts.title', text: 'features.contracts.text' },
  { icon: PiggyBank, title: 'features.plans.title', text: 'features.plans.text' },
  { icon: ReceiptText, title: 'features.taxes.title', text: 'features.taxes.text' },
  { icon: LineChart, title: 'features.forecast.title', text: 'features.forecast.text' },
  { icon: Sparkles, title: 'features.model.title', text: 'features.model.text' },
  { icon: Bell, title: 'features.install.title', text: 'features.install.text' },
]
</script>

<template>
  <section aria-labelledby="features" class="section-edge px-4 py-20 sm:px-6 sm:py-28">
    <SectionHeading
      id="features"
      :eyebrow="t('features.eyebrow')"
      :icon="Layers"
      :title="t('features.title', { product })"
    />
    <ul class="mx-auto mt-14 grid max-w-6xl gap-6 sm:grid-cols-2 lg:grid-cols-3">
      <li v-for="feature in features" :key="feature.title">
        <UiCard class="h-full gap-4 shadow-none">
          <UiCardHeader class="gap-4">
            <span class="flex size-10 items-center justify-center rounded-md bg-muted text-primary">
              <component :is="feature.icon" class="size-5" aria-hidden="true" />
            </span>
            <h3 class="text-lg leading-snug font-semibold">{{ t(feature.title) }}</h3>
          </UiCardHeader>
          <UiCardContent class="text-muted-foreground">{{ t(feature.text, { product }) }}</UiCardContent>
        </UiCard>
      </li>
    </ul>
  </section>
</template>
