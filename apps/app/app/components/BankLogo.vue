<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  Banknote,
  CalendarClock,
  ChartLine,
  CreditCard,
  HandCoins,
  Landmark,
  PiggyBank,
  Wallet,
  WalletCards,
} from '@lucide/vue'
import type { Account, AccountKind } from '@cashflut/api-client'

// The logo of an account, or of the bank of a connection or a list. The field has one size in every
// state, so that nothing moves while a logo loads. The name always stands next to it.
const props = defineProps<{ compact?: boolean; account?: Account; bank?: { logo_id?: string | null } }>()
const { $settings } = useNuxtApp()

const icons = {
  current: WalletCards,
  savings: PiggyBank,
  fixed_term: CalendarClock,
  card: CreditCard,
  loan: HandCoins,
  cash: Banknote,
  depot: ChartLine,
  other: Wallet,
} satisfies Record<AccountKind, unknown>

const icon = computed(() => (props.account ? icons[props.account.kind] : Landmark))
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
    class="relative inline-flex h-[40px] w-[80px] shrink-0 items-center justify-center overflow-hidden rounded-md border"
    :class="[loaded ? 'bg-(--logo)' : 'bg-muted', compact && 'w-10! border-0 bg-transparent!']"
  >
    <CustomMark
      v-if="compact && !loaded && account"
      :color-key="account.institution?.name ?? account.id"
      :initials="(account.institution?.name || account.name).slice(0, 2).toLocaleUpperCase()"
    />
    <CustomMark v-else-if="!loaded && account" :color-key="account.institution?.name ?? account.id"
      ><component :is="icon" class="size-5"
    /></CustomMark>
    <component :is="icon" v-else-if="!loaded" class="size-5 text-muted-foreground" aria-hidden="true" />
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
