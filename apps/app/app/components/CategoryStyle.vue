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
        class="size-11"
        :variant="color === key ? 'default' : 'ghost'"
        :aria-pressed="color === key"
        :aria-label="t(`categories.colors.${key}`)"
        @click="color = key"
      >
        <CategoryMark :mark="{ color: key, icon }" />
      </UiButton>
    </div>
  </fieldset>
  <fieldset>
    <legend>{{ t('categories.icon') }}</legend>
    <div class="flex flex-wrap gap-1">
      <UiButton
        v-for="(symbol, key) in categoryIcons"
        :key="key"
        type="button"
        class="size-11"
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
