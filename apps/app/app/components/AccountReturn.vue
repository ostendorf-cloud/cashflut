<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { ProviderReturn } from '#ui/accounts'

const props = defineProps<{ handoff: ProviderReturn }>()
const panel = useAccountPanel(undefined, props.handoff)
const { state, labels } = panel

// On a provider return the shared form stays pending until navigation finishes.
// Only a completed change ends the session while keeping the same sign-in methods.
const notify = useNotify()
const { t } = useI18n()
let action: string | undefined
watch(
  () => state.selected,
  (command) => {
    if (command) action = command.action
  },
)
watch(
  () => state.snapshot,
  (current, previous) => {
    if (!previous?.account || !current || current.account || current.offered !== previous.offered) return
    if (action === 'change_password') notify.success(t('security.signInAgain'))
    if (action === 'deletion') notify.success(labels.value.accepted)
  },
  { flush: 'sync' },
)
</script>

<template>
  <AccountSignIn :state="state" :labels="labels" />
  <AccountDialog v-if="!state.loginReturn" :panel="panel" />
</template>
