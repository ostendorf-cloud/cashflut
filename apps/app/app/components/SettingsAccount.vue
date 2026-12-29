<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { AccountPanel } from '../composables/useAccountPanel'

const props = defineProps<{ panel: AccountPanel }>()
const { t } = useI18n()
const session = useSessionStore()
const { state, labels } = props.panel
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.account.title') }}</h2>
      <UiCardDescription>{{ t('settings.account.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-6">
      <dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[10rem_1fr]">
        <dt class="text-muted-foreground">{{ t('settings.account.email') }}</dt>
        <dd class="break-words">{{ session.me?.email || t('settings.account.none') }}</dd>
        <dt class="text-muted-foreground">{{ t('settings.account.household') }}</dt>
        <dd class="break-words">{{ session.household?.name || t('settings.account.noHousehold') }}</dd>
      </dl>
      <p role="status" class="text-sm empty:hidden">{{ state.selected ? '' : state.message }}</p>
      <div v-if="!state.snapshot && !state.pending">
        <UiButton variant="outline" class="max-md:h-11" @click="state.reload">{{ labels.retry }}</UiButton>
      </div>
      <CustomProfileEditor
        v-if="state.snapshot?.account && labels.editor"
        :key="state.snapshot.account.id"
        :account="state.snapshot.account"
        :state="state"
        :labels="labels.editor"
        :cancel="labels.cancel"
      />
    </UiCardContent>
  </UiCard>
</template>
