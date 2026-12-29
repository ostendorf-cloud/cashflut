<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeProviderReturn } from '#ui/accounts'
import { preferredLocale } from '#ui/locale'

// The provider leads the browser here after a sign-in, a new link or a proof. The page ends what was
// started and goes back to where it started. The address is fixed, so it has no language.
definePageMeta({ i18n: false, layout: 'blank' })

const { $accounts } = useNuxtApp()
const { t, locale, locales, setLocale } = useI18n()
const localePath = useLocalePath()
const codes = locales.value.map((item) => item.code)
await setLocale(returnLocale(codes) ?? preferredLocale(codes, 'en-US'))
useHead({ title: () => t('accountReturn.title') })

// The person may be another one now, so nothing that was read before stays.
useSessionStore().clear()
const handoff = await takeProviderReturn(useRouter(), $accounts)
const panel = useAccountPanel(undefined, handoff)
const { state, labels } = panel
const waiting = computed(() => state.pending || !!state.selected || !!state.result.codes)
</script>

<template>
  <section class="flex flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('accountReturn.title') }}</h1>
    <p role="status">{{ state.selected ? '' : state.message }}</p>
    <div v-if="!waiting">
      <UiButton v-if="handoff && !state.snapshot" class="max-md:h-11" @click="state.reload">
        {{ labels.retry }}
      </UiButton>
      <UiButton v-else-if="state.returning" class="max-md:h-11" @click="state.dismiss">
        {{ t('accountReturn.back') }}
      </UiButton>
      <UiButton v-else as-child class="max-md:h-11">
        <NuxtLink :to="localePath('/', locale)">{{ t('accountReturn.home') }}</NuxtLink>
      </UiButton>
    </div>
    <AccountDialog :panel="panel" />
  </section>
</template>
