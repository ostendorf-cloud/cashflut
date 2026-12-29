<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
const { languages, language } = useAppearance()
const labels = computed(() => settingsLabels[locale.value])
const groups = computed(() => [
  {
    id: 'general',
    label: labels.value.general,
    cards: ['account', 'appearance', 'notifications', 'interestTax', 'security'],
  },
  { id: 'ai', label: labels.value.ai, cards: ['ai'] },
  { id: 'data', label: labels.value.data, cards: ['export', 'delete'] },
])
const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('nav.settings') })

const panel = useAccountPanel()
const { state } = panel
watch(locale, keepReturnLocale, { immediate: true })
watch(
  () => state.snapshot?.account,
  (account) => account && session.update(account),
)
// A new password, a deletion or another device ended the session.
watch(
  () => !state.pending && !!state.snapshot && !state.snapshot.account,
  async (ended) => {
    if (!ended) return
    session.clear()
    await navigateTo(localePath('/sign-in'))
  },
)
</script>

<template>
  <div>
    <CustomSettingsPage
      :labels="labels"
      :groups="groups"
      :card-labels="{ interestTax: t('interestTax.title'), security: t('settings.security.title') }"
    >
      <template #account>
        <CustomSettingsAccount
          :labels="labels"
          :display-name="session.me?.name || t('settings.account.none')"
          :email="session.me?.email || t('settings.account.none')"
        >
          <p>{{ t('settings.account.text') }}</p>
          <dl>
            <dt class="text-muted-foreground">{{ t('settings.account.household') }}</dt>
            <dd class="break-words">{{ session.household?.name || t('settings.account.noHousehold') }}</dd>
          </dl>
          <p role="status" class="text-sm empty:hidden">{{ state.selected ? '' : state.message }}</p>
          <div v-if="!state.snapshot && !state.pending">
            <UiButton variant="outline" class="max-md:h-11" @click="state.reload">{{
              panel.labels.value.retry
            }}</UiButton>
          </div>
          <CustomProfileEditor
            v-if="state.snapshot?.account && panel.labels.value.editor"
            :key="state.snapshot.account.id"
            :account="state.snapshot.account"
            :state="state"
            :labels="panel.labels.value.editor"
            :cancel="panel.labels.value.cancel"
          /> </CustomSettingsAccount
      ></template>
      <template #security><SettingsSecurity :panel="panel" /></template>
      <template #appearance
        ><CustomSettingsAppearance v-model:locale="language" :labels="labels" :locales="languages"
      /></template>
      <template #notifications><SettingsNotifications /></template>
      <template #interestTax
        ><CustomSettingsCard :title="t('interestTax.title')"
          ><div class="flex flex-col gap-4">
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
            /></div></CustomSettingsCard
      ></template>
      <template #ai="{ active }"><SettingsAi :active="active" /></template>
      <template #export><SettingsExport /></template>
      <template #delete="{ active }"><DeletionReview :panel="panel" :active="active" /></template>
    </CustomSettingsPage>
    <AccountDialog v-if="state.selected?.action !== 'deletion'" :panel="panel" />
  </div>
</template>
