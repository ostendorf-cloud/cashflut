<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import type { Language } from '@cashflut/api-client'

const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const session = useSessionStore()
const route = useRoute()
const localePath = useLocalePath()
const base = useRuntimeConfig().app.baseURL

// A subscription of somebody else on this device is removed, and the own one follows the language.
watch(
  [() => session.me?.id, locale],
  ([user, language]) => {
    if (user) void reconcileSubscription($api, base, user, language as Language)
  },
  { immediate: true },
)

useFocusMainHeading()
useLiveEvents()
</script>

<template>
  <UiSidebarProvider>
    <SkipLink />
    <AppSidebar />
    <UiSidebarInset id="main" tabindex="-1" class="min-w-0 outline-none">
      <header class="flex h-14 items-center gap-2 border-b px-4 md:hidden">
        <CustomSidebarTrigger :label="t('nav.toggle')" />
        <span class="font-semibold">{{ product }}</span>
      </header>
      <div
        class="w-full flex-1 p-4 md:p-8"
        :class="[
          '@max-xs/page-frame:[&_[data-slot=button]]:h-auto @max-xs/page-frame:[&_[data-slot=button]]:min-h-11',
          '@max-xs/page-frame:[&_[data-slot=button]]:max-w-full @max-xs/page-frame:[&_[data-slot=button]]:whitespace-normal',
          '@max-xs/page-frame:[&_[data-slot=badge]]:max-w-full @max-xs/page-frame:[&_[data-slot=badge]]:whitespace-normal',
        ]"
      >
        <div
          data-page-content
          class="mx-auto w-full"
          :class="route.path === localePath('/settings') ? 'max-w-[880px]' : 'max-w-[1280px]'"
        >
          <ConsentBanner
            v-if="
              route.path === localePath('/accounts') || route.path.startsWith(localePath('/accounts') + '/')
            "
          />
          <slot />
        </div>
      </div>
    </UiSidebarInset>
    <UpdateNotice />
  </UiSidebarProvider>
</template>
