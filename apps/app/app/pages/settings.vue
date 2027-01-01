<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
const { t, locale } = useI18n()
const labels = computed(() => settingsLabels[locale.value])
const groups = computed(() => [
  {
    id: 'general',
    label: t('settings.notifications.tab'),
    cards: ['notifications', 'interestTax'],
  },
  { id: 'ai', label: labels.value.ai, cards: ['ai'] },
])
const session = useSessionStore()
useHead({ title: () => t('nav.settings') })
</script>
<template>
  <CustomSettingsPage
    class="[&_a.absolute]:opacity-0 [&_a.absolute:focus-visible]:opacity-100 [&_div[id]:hover>a.absolute]:opacity-100"
    app-only
    :description="t('settings.description')"
    :labels="labels"
    :groups="groups"
    :card-labels="{ interestTax: t('interestTax.title') }"
  >
    <template #notifications><SettingsNotifications /></template>
    <template #interestTax
      ><details class="rounded-xl border bg-card p-5">
        <summary class="cursor-pointer font-semibold">{{ t('interestTax.title') }}</summary>
        <div class="flex flex-col gap-4">
          <p class="text-sm">{{ t('interestTax.intro') }}</p>
          <InterestTaxForm
            v-if="session.me"
            :key="session.me.personal_space_id + locale"
            :space="session.me.personal_space_id"
          /><InterestTaxForm
            v-if="session.household"
            :key="session.household.id + locale"
            :space="session.household.id"
            household
          />
        </div></details
    ></template>
    <template #ai="{ active }"><SettingsAi :active="active" /></template>
  </CustomSettingsPage>
</template>
