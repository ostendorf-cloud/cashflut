<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
definePageMeta({ layout: 'blank' })

const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('signIn.title') })

const { state, labels } = useAccountPanel(localePath('/'))
watch(locale, keepReturnLocale, { immediate: true })

watch(
  () => !state.pending && !!state.snapshot?.account,
  async (signedIn) => {
    if (!signedIn) return
    session.clear()
    await navigateTo(localePath('/'))
  },
)
</script>

<template>
  <CustomPageFrame kind="full">
    <AccountSignIn :state="state" :labels="labels" />
    <LegalLinks class="mx-auto mt-6 w-fit" />
  </CustomPageFrame>
</template>
