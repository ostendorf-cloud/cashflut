<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { AccountPanel } from '../composables/useAccountPanel'

// The dialog of a sign-in or of a change of the account: its fields, the proof, the setup of an
// authenticator app and the recovery codes, which appear once.
const props = defineProps<{ panel: AccountPanel }>()
const { t } = useI18n()
const saveFile = useSaveFile()
const state = props.panel.state
const labels = props.panel.labels

const codes = computed(() => state.result.codes?.join('\n'))
const setup = computed(() => (state.selected ? state.result.setup : undefined))
const key = computed(() =>
  setup.value ? (new URL(setup.value).searchParams.get('secret')?.match(/.{1,4}/g) ?? []).join(' ') : '',
)
// A provider and a passkey need no field. The dialog says only what went wrong.
const direct = computed(() => ['provider', 'passkey'].includes(state.selected?.action ?? ''))
const open = computed(() => !!codes.value || (!!state.selected && !(direct.value && state.pending)))

function saveCodes() {
  saveFile(new Blob([`${codes.value}\n`], { type: 'text/plain' }), t('security.codesFile'))
}

let trigger: Element | null = null
watch(
  () => !!state.selected,
  (selected) => {
    if (selected) trigger = document.activeElement
  },
  { flush: 'sync' },
)
function restore(event: Event) {
  event.preventDefault()
  if (trigger instanceof HTMLElement && trigger.isConnected) trigger.focus()
}
// The codes appear once, so a click beside the dialog does not close it.
function keepCodes(event: Event) {
  if (codes.value) event.preventDefault()
}
</script>

<template>
  <UiDialog :open="open" @update:open="!$event && state.dismiss()">
    <CustomDialogContent
      class="max-h-[90dvh] overflow-y-auto"
      :close-label="labels.dismiss"
      @close-auto-focus="restore"
      @interact-outside="keepCodes"
    >
      <div v-if="setup" class="grid min-w-0 gap-3 pe-8">
        <p>{{ t('security.scan') }}</p>
        <TotpQrCode :value="setup" :label="t('security.qr')" />
        <CopyBlock :label="t('security.key')" :value="key" />
        <a :href="setup" class="underline">{{ t('security.openApp') }}</a>
      </div>
      <CustomAccountForm
        v-if="state.selected"
        :key="state.selected.action"
        :command="state.selected"
        :state="state"
        :labels="labels"
        @submit="state.submit"
      />
      <template v-else-if="codes">
        <UiDialogHeader>
          <UiDialogTitle>{{ t('security.codesTitle') }}</UiDialogTitle>
          <UiDialogDescription>{{ labels.codes }}</UiDialogDescription>
        </UiDialogHeader>
        <CopyBlock :label="t('security.codesTitle')" :value="codes" />
        <CustomDialogFooter :close-label="labels.dismiss">
          <UiButton class="max-md:h-11" @click="saveCodes">
            {{ t('security.saveCodes') }}
          </UiButton>
        </CustomDialogFooter>
      </template>
    </CustomDialogContent>
  </UiDialog>
</template>
