<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeProviderReturn, type ProviderReturn } from '#ui/accounts'
import { preferredLocale } from '#ui/locale'

// The provider leads the browser here after a sign-in, a new link or a proof. The page ends what was
// started and goes back to where it started. The address is fixed, so it has no language.
definePageMeta({ i18n: false, layout: 'blank' })

const { $accounts } = useNuxtApp()
const { t, locale, locales, setLocale } = useI18n()
const localePath = useLocalePath()
const codes = locales.value.map((item) => item.code)
await setLocale(returnLocale(codes) ?? preferredLocale(codes, 'en-US'))
useHead({ title: () => t('signIn.title') })

// The person may be another one now, so nothing that was read before stays.
useSessionStore().clear()
const router = useRouter()
const handoff = shallowRef<ProviderReturn>()
onMounted(async () => {
  handoff.value = await takeProviderReturn(router, $accounts)
  if (!handoff.value) await router.replace(localePath('/', locale.value))
})
</script>

<template>
  <CustomPageFrame kind="full">
    <AccountReturn v-if="handoff" :handoff="handoff" />
    <p v-else role="status">{{ t('states.loading') }}</p>
  </CustomPageFrame>
</template>
