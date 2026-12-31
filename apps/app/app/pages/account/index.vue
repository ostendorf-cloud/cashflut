<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
const { languages, language } = useAppearance()
const labels = computed(() => settingsLabels[locale.value])
const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('settings.account.title') })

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
const panels = computed(() => ({
  profile: { label: t('settings.account.profile') },
  password: { label: panel.labels.value.password },
  'second-factor': { label: t('settings.security.totp') },
  'linked-sign-ins': { label: t('settings.security.provider') },
  ...(state.snapshot?.offered.passkey ? { passkeys: { label: t('settings.security.passkeys') } } : {}),
  export: { label: labels.value.export },
  delete: { label: labels.value.review },
}))
</script>
<template>
  <div>
    <CustomAccountPage
      :labels="{
        ...labels,
        title: t('settings.account.title'),
        signIn: t('settings.security.title'),
        devices: '',
        close: t('dialog.close'),
        loading: t('states.loading'),
      }"
      :profile="
        session.me
          ? {
              id: session.me.id,
              name: session.me.name || '',
              email: session.me.email || t('settings.account.none'),
              pictureUrl: session.pictureUrl,
            }
          : undefined
      "
      :panels="panels"
      :loading="!state.snapshot && state.pending"
      :error="!state.snapshot && !state.pending ? state.message || panel.labels.value.error : undefined"
      @retry="state.reload"
    >
      <template #profile>
        <p>{{ t('settings.account.text') }}</p>
        <dl>
          <dt class="text-muted-foreground">{{ t('settings.account.household') }}</dt>
          <dd class="break-words">{{ session.household?.name || t('settings.account.noHousehold') }}</dd>
        </dl>
        <p role="status" class="text-sm empty:hidden">{{ state.selected ? '' : state.message }}</p>
        <CustomProfileEditor
          v-if="state.snapshot?.account && panel.labels.value.editor"
          :key="state.snapshot.account.id"
          :account="state.snapshot.account"
          :state="state"
          :labels="panel.labels.value.editor"
          :cancel="panel.labels.value.cancel"
        />
      </template>
      <template #password><SettingsSecurity :panel="panel" method="password" /></template>
      <template #second-factor><SettingsSecurity :panel="panel" method="second-factor" /></template>
      <template #linked-sign-ins><SettingsSecurity :panel="panel" method="linked-sign-ins" /></template>
      <template #passkeys><SettingsSecurity :panel="panel" method="passkeys" /></template>
      <template #appearance>
        <div class="divide-y [&_button]:min-h-11" data-ui-account-part="language and appearance">
          <div class="flex flex-wrap items-center justify-between gap-2">
            {{ labels.language }}
            <CustomLanguageSwitch
              v-model="language"
              show-name
              :locales="languages"
              :label="labels.language"
            />
          </div>
          <div class="flex flex-wrap items-center justify-between gap-2">
            {{ labels.theme }}
            <CustomThemeSwitch
              show-name
              :label="labels.theme"
              :light-label="labels.light"
              :dark-label="labels.dark"
              :system-label="labels.system"
            />
          </div>
        </div>
      </template>
      <template #export><SettingsExport /></template>
      <template #delete><DeletionReview :panel="panel" active /></template>
    </CustomAccountPage>
  </div>
</template>
