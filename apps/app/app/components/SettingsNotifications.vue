<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
import { product } from '../../shared/product'

// Notifications: the switch of this device with one line that says what its state means, and what
// the person hears about on all devices.
import type { Schemas } from '@cashflut/api-client'

const { t, locale } = useI18n()
const { state, busy, failed, refresh, set } = usePush()

const texts: Record<PushState, string | null> = {
  loading: null,
  unsupported: 'settings.notifications.unsupported',
  install: 'settings.notifications.install',
  unconfigured: 'settings.notifications.unconfigured',
  denied: 'settings.notifications.denied',
  off: 'settings.notifications.text',
  on: 'settings.notifications.text',
}
const line = computed(() => (failed.value ? 'settings.notifications.failed' : texts[state.value]))

onMounted(refresh)

type Kind = Exclude<keyof Schemas['PushSettings'], 'low_leftover_below'>

const kinds: { kind: Kind; label: string }[] = [
  { kind: 'consent_ending', label: 'settings.notifications.kinds.consent_ending' },
  { kind: 'sync_failing', label: 'settings.notifications.kinds.sync_failing' },
  { kind: 'unusual_charge', label: 'settings.notifications.kinds.unusual_charge' },
  { kind: 'double_charge', label: 'settings.notifications.kinds.double_charge' },
  { kind: 'low_leftover', label: 'settings.notifications.kinds.low_leftover' },
  { kind: 'notice_date', label: 'settings.notifications.kinds.notice_date' },
  { kind: 'deposit_ending', label: 'settings.notifications.kinds.deposit_ending' },
  { kind: 'offer_ending', label: 'settings.notifications.kinds.offer_ending' },
]

const notify = useNotify()
const { setPushSettings } = useMutations()
const config = usePushConfigQuery()
const query = usePushSettingsQuery()
const settings = computed(() => query.data.value)
// The choices hold for every device, so they also show on a browser that cannot receive a message.
const offered = computed(() => config.status.value !== 'pending' && config.data.value?.public_key !== null)

const groups = [
  { title: 'settings.notifications.bank', rows: kinds.slice(0, 2) },
  { title: 'settings.notifications.charges', rows: kinds.slice(2, 5) },
  { title: 'settings.notifications.deadlines', rows: kinds.slice(5) },
]
const amount = ref('')
const dirty = ref(false)
const amountError = ref('')
const saving = reactive(new Set<Kind>())
watch(
  () => settings.value?.low_leftover_below,
  (value) => {
    if (value !== undefined && !dirty.value) amount.value = amountInput(locale.value, value)
  },
  { immediate: true },
)

// Blur fires before the adjacent switch click. Queue partial writes without disabling other controls.
const write = notificationWriter((change) => setPushSettings.mutateAsync(change))
async function toggle(kind: Kind, value: boolean) {
  if (saving.has(kind)) return
  saving.add(kind)
  try {
    await write({ [kind]: value })
  } catch (error) {
    notify.failure(error)
  } finally {
    saving.delete(kind)
  }
}
function editAmount() {
  dirty.value = true
  amountError.value = ''
}
async function saveAmount() {
  if (!dirty.value) return
  const input = amount.value
  const value = parseEnteredAmount(locale.value, input)
  if (value === null) {
    amountError.value = t('settings.notifications.kinds.amountError')
    return
  }
  amountError.value = ''
  try {
    await write({ low_leftover_below: value })
    if (amount.value === input) {
      dirty.value = false
      amount.value = amountInput(locale.value, value)
    }
    notify.success(t('settings.notifications.kinds.saved'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <CustomSettingsNotifications
    :labels="{
      ...settingsLabels[locale],
      notifications: t('settings.notifications.device'),
      browser: t('settings.notifications.label'),
      unsupported: line ? t(line, { product }) : t('states.loading'),
      denied: t('settings.notifications.denied', { product }),
    }"
    :available="state === 'on' || state === 'off' || state === 'denied'"
    :permission="state === 'denied' ? 'denied' : 'default'"
    :model-value="state === 'on'"
    :pending="busy"
    :success="t('settings.notifications.text', { product })"
    :error="failed ? t('settings.notifications.failed', { product }) : undefined"
    @update:model-value="set"
  />
  <div
    v-if="offered"
    role="group"
    :aria-label="t('settings.notifications.kinds.title')"
    class="mt-4 grid gap-4"
  >
    <div v-if="!settings && query.status.value !== 'error'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-64" />
    </div>
    <UiAlert v-else-if="!settings" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('settings.notifications.kinds.failed') }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <template v-else>
      <CustomSettingsCard v-for="group in groups" :key="group.title" :title="t(group.title)">
        <CustomSettingsRow v-for="entry in group.rows" :key="entry.kind">
          <label class="text-sm font-medium" :for="'notify-' + entry.kind">{{ t(entry.label) }}</label>
          <p v-if="entry.kind === 'consent_ending'" class="text-sm text-muted-foreground">
            {{ t('settings.notifications.kinds.advance') }}
          </p>
          <template v-if="entry.kind === 'low_leftover'">
            <label for="threshold" class="block text-sm text-muted-foreground">{{
              t('settings.notifications.kinds.amount')
            }}</label>
            <p class="text-xs text-muted-foreground">{{ t('settings.notifications.kinds.text') }}</p>
            <p v-if="amountError" role="alert" class="text-sm text-destructive">{{ amountError }}</p>
          </template>
          <template #control>
            <UiInput
              v-if="entry.kind === 'low_leftover'"
              id="threshold"
              v-model="amount"
              class="w-24 max-w-[calc(100%-3rem)] text-right tabular-nums"
              inputmode="decimal"
              :aria-invalid="!!amountError"
              @update:model-value="editAmount"
              @blur="saveAmount" />
            <UiSwitch
              :id="'notify-' + entry.kind"
              :model-value="settings[entry.kind]"
              :disabled="saving.has(entry.kind)"
              @update:model-value="(value: boolean) => toggle(entry.kind, value)"
          /></template>
        </CustomSettingsRow>
      </CustomSettingsCard>
    </template>
  </div>
</template>
