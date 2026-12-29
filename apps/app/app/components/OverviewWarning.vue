<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{ line: Schemas['OverviewLine'] }>()
const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const accounts = useAccountsQuery()
const account = computed(() => accounts.data.value?.items.find((a) => a.id === props.line.account_id))
const canSet = computed(() => {
  const a = account.value
  if (!a || a.managed_by.user_id !== session.me?.id || a.valuation?.linked) return false
  if (a.connected) {
    return (
      props.line.kind === 'missing' &&
      a.balances.some((unit) => unit.currency === props.line.currency && unit.entry_allowed)
    )
  }
  return ['unknown_source', 'missing', 'disconnected'].includes(props.line.kind)
})
const open = ref(false)
</script>
<template>
  <div class="space-y-2 wrap-anywhere">
    <p>
      <NuxtLink class="underline" :to="localePath(`/accounts/${line.account_id}`)">{{ line.name }}</NuxtLink>
      {{ t(`overview.kind.${line.kind}`) }}
    </p>
    <div class="flex flex-wrap gap-2">
      <UiButton v-if="canSet" variant="outline" @click="open = true">{{
        t('account.setBalance.action')
      }}</UiButton>
      <UiButton as-child variant="outline"
        ><NuxtLink :to="localePath('/bank-access')">{{ t('nav.bankAccess') }}</NuxtLink></UiButton
      >
    </div>
    <BalanceDialog v-if="canSet && account" v-model:open="open" :account="account" :missing="line.currency" />
  </div>
</template>
