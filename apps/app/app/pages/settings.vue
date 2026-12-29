<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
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
  <section class="flex max-w-3xl flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('nav.settings') }}</h1>
    <SettingsAccount :panel="panel" />
    <SettingsSecurity :panel="panel" />
    <SettingsAppearance />
    <SettingsNotifications />
    <SettingsAi />
    <SettingsExport />
    <SettingsDelete :panel="panel" />
    <AccountDialog :panel="panel" />
  </section>
</template>
