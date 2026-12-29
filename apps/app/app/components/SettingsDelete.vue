<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'
import type { AccountPanel } from '../composables/useAccountPanel'

// The person first sees what is lost. The next dialog asks for a proof and sends the request.
const props = defineProps<{ active: boolean; panel: AccountPanel }>()
const { t } = useI18n()
const session = useSessionStore()
const { state } = props.panel
const confirm = ref(false)
watch(
  () => props.active,
  (active) => {
    if (!active) confirm.value = false
  },
)
const deletion = computed(() => state.choices.find((command) => command.action === 'deletion'))

const taxWarning = useTaxWarning(() => (confirm.value ? {} : null))
const documentWarning = useDocumentWarning(() => (confirm.value ? {} : null))

function next() {
  if (deletion.value) state.choose(deletion.value)
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.delete.title') }}</h2>
      <UiCardDescription>{{ t('settings.delete.text', { product }) }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent>
      <UiButton
        variant="destructive"
        class="max-md:h-11"
        :disabled="!deletion || state.pending"
        @click="confirm = true"
      >
        {{ t('settings.delete.action') }}
      </UiButton>
      <ConfirmDialog
        v-model:open="confirm"
        :title="t('settings.delete.confirmTitle')"
        :description="t('settings.delete.confirmText', { email: session.me?.email ?? '' })"
        :confirm-label="t('settings.delete.next')"
        :note="[taxWarning.note.value, documentWarning.note.value].filter(Boolean).join(' ')"
        :blocked="taxWarning.blocked.value || documentWarning.blocked.value"
        @confirm="next"
      />
    </UiCardContent>
  </UiCard>
</template>
