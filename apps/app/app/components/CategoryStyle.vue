<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
const icon = defineModel<Schemas['CategoryIcon']>('icon')
const color = defineModel<Schemas['CategoryColor']>('color')
const { t } = useI18n()
</script>
<template>
  <fieldset>
    <legend>{{ t('categories.color') }}</legend>
    <div class="flex flex-wrap gap-1">
      <UiButton
        v-for="key in categoryColors"
        :key="key"
        type="button"
        class="size-11 rounded-full p-1"
        variant="ghost"
        :aria-pressed="color === key"
        :aria-label="t(`categories.colors.${key}`)"
        @click="color = key"
      >
        <span
          class="size-8 rounded-full"
          :class="color === key && 'ring-2 ring-offset-2 ring-offset-background'"
          :style="{ backgroundColor: 'var(--category-' + key + '-fill)' }"
        />
      </UiButton>
    </div>
  </fieldset>
  <fieldset>
    <legend>{{ t('categories.icon') }}</legend>
    <div class="grid grid-cols-6 gap-1 sm:grid-cols-8">
      <UiButton
        v-for="(symbol, key) in categoryIcons"
        :key="key"
        type="button"
        class="h-11 w-full"
        :variant="icon === key ? 'default' : 'outline'"
        :aria-pressed="icon === key"
        :aria-label="t(`categories.icons.${key}`)"
        @click="icon = key"
      >
        <component :is="symbol" aria-hidden="true" />
      </UiButton>
    </div>
  </fieldset>
</template>
