<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Landmark } from '@lucide/vue'
import type { Account } from '@cashflut/api-client'

// The logo of an account, or of the bank of a connection or a list. The field is one square in every
// state, so that nothing moves while a logo loads. The name always stands next to it.
// Without a logo and without a name for the mark, a bank shows an icon.
const props = defineProps<{ account?: Account; bank?: { logo_id?: string | null }; bankName?: string }>()
const { $settings } = useNuxtApp()

// A bank has one color on every page, so its name comes before the one of the account.
const mark = computed(() => {
  const { account, bankName } = props
  const name = account ? account.institution?.name || account.name : bankName
  if (!name) return null
  return {
    colorKey: account ? (account.institution?.name ?? account.id) : name,
    initials: name.slice(0, 2).toLocaleUpperCase(),
  }
})
const address = computed(() => {
  const path = logoPath(props.account ?? props.bank ?? {})
  return path && `${$settings.api_url}${path}`
})

const loaded = ref(false)
const failed = ref(false)
watch(address, () => {
  loaded.value = false
  failed.value = false
})
</script>

<template>
  <span
    data-slot="bank-logo"
    class="relative inline-flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-lg"
    :class="loaded ? 'bg-(--logo)' : !mark && 'border bg-muted'"
  >
    <CustomMark v-if="mark && !loaded" v-bind="mark" />
    <Landmark v-else-if="!loaded" class="size-5 text-muted-foreground" aria-hidden="true" />
    <img
      v-if="address && !failed"
      :key="address"
      :src="address"
      alt=""
      loading="lazy"
      decoding="async"
      class="absolute inset-0 size-full object-contain p-1"
      :class="{ 'opacity-0': !loaded }"
      @load="loaded = true"
      @error="failed = true"
    />
  </span>
</template>
