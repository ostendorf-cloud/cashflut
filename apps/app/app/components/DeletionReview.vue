<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'
import { accountClient } from '#ui/accounts'
import type { AccountPanel } from '../composables/useAccountPanel'

const props = defineProps<{ panel: AccountPanel; active: boolean }>()
const { state, labels } = props.panel
const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const { $accounts } = useNuxtApp()
const verify = computed(
  () => session.me?.deletion_mail && !state.snapshot?.deletion?.email_confirmation_required,
)
const sending = ref(false)
const message = ref('')
const target = () => (props.active && !verify.value && !state.snapshot?.deletion?.pending ? {} : null)
const tax = useTaxWarning(target)
const documents = useDocumentWarning(target)
watchEffect((cleanup) => {
  props.panel.reviewDocuments(documents.documentSet.value)
  cleanup(() => {
    props.panel.reviewDocuments()
  })
})
const note = computed(() => [tax.note.value, documents.note.value].filter(Boolean).join(' '))
const blocked = computed(() =>
  tax.blocked.value || documents.blocked.value ? note.value || t('states.loading') : undefined,
)
watch(
  () => props.active,
  (active) => {
    if (!active && state.selected?.action === 'deletion') state.dismiss()
  },
)

onBeforeUnmount(() => {
  if (state.selected?.action === 'deletion') state.dismiss()
})

function retryCounts() {
  if (tax.failed.value) void tax.retry()
  if (documents.failed.value) void documents.retry()
}

async function request() {
  if (sending.value) return
  sending.value = true
  try {
    await accountClient($accounts).POST('/v1/accounts/current/email-confirmation', {
      params: { header: { Origin: location.origin } },
    })
    message.value = t('settings.delete.sent')
  } catch {
    message.value = labels.value.error
  } finally {
    sending.value = false
  }
}
</script>
<template>
  <CustomSettingsCard
    v-if="!state.snapshot?.deletion || session.me?.deletion_mail === undefined"
    :title="labels.deletion"
  >
    <p role="status">{{ state.pending ? labels.pending : labels.error }}</p>
    <UiButton :disabled="state.pending" @click="state.reload">{{ labels.retry }}</UiButton>
  </CustomSettingsCard>
  <CustomSettingsCard v-else-if="verify" :title="labels.deletion" :description="t('settings.delete.verify')">
    <UiButton :disabled="sending" @click="request">{{ t('settings.delete.send') }}</UiButton>
    <p role="status">{{ message }}</p>
    <UiButton variant="outline" :disabled="state.pending" @click="state.reload">{{
      t('settings.delete.refresh')
    }}</UiButton>
  </CustomSettingsCard>
  <CustomSettingsCard v-else-if="tax.failed.value || documents.failed.value" :title="labels.deletion">
    <p role="status">{{ note }}</p>
    <UiButton @click="retryCounts">{{ labels.retry }}</UiButton>
  </CustomSettingsCard>
  <CustomAccountDeletion
    v-else
    :state="state"
    :labels="labels"
    :locale="locale"
    :blocked="blocked"
    :consequences="[t('settings.delete.loss', { product }), note].join(' ')"
  >
    <template #export
      ><SettingsExport /><NuxtLink class="underline" :to="localePath('/taxes')">{{
        t('settings.delete.taxes')
      }}</NuxtLink></template
    >
  </CustomAccountDeletion>
</template>
