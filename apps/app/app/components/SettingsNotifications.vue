<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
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

const amount = ref('')
const amountError = ref<string>()
watch(
  () => settings.value?.low_leftover_below,
  (value) => {
    if (value !== undefined) amount.value = amountInput(locale.value, value)
  },
  { immediate: true },
)

async function save(change: Schemas['PushSettingsInput'], done?: string) {
  try {
    await setPushSettings.mutateAsync(change)
    if (done) notify.success(t(done))
  } catch (error) {
    notify.failure(error)
  }
}

async function saveAmount() {
  const value = parseEnteredAmount(locale.value, amount.value)
  amountError.value = value === null ? 'settings.notifications.kinds.amountError' : undefined
  if (value !== null) await save({ low_leftover_below: value }, 'settings.notifications.kinds.saved')
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.notifications.title') }}</h2>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-3">
      <div class="flex items-center gap-3">
        <UiSwitch
          id="notifications"
          :model-value="state === 'on'"
          :disabled="busy || (state !== 'on' && state !== 'off')"
          aria-describedby="notifications-state"
          @update:model-value="set"
        />
        <UiLabel for="notifications" class="font-normal">{{ t('settings.notifications.label') }}</UiLabel>
      </div>
      <p id="notifications-state" role="status" class="text-muted-foreground text-sm">
        {{ line ? t(line, { product }) : '' }}
      </p>
      <div v-if="offered" role="group" aria-labelledby="notification-kinds" class="mt-2 flex flex-col gap-3">
        <h3 id="notification-kinds" class="font-medium">{{ t('settings.notifications.kinds.title') }}</h3>
        <p class="text-muted-foreground text-sm">{{ t('settings.notifications.kinds.text') }}</p>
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
          <div v-for="entry in kinds" :key="entry.kind" class="flex flex-col gap-2">
            <div class="flex min-h-11 items-center gap-3">
              <UiSwitch
                :id="`notify-${entry.kind}`"
                :model-value="settings[entry.kind]"
                :disabled="setPushSettings.isLoading.value"
                @update:model-value="(value: boolean) => save({ [entry.kind]: value })"
              />
              <UiLabel :for="`notify-${entry.kind}`" class="font-normal">{{ t(entry.label) }}</UiLabel>
            </div>
            <form
              v-if="entry.kind === 'low_leftover'"
              class="flex flex-col items-start gap-2"
              novalidate
              @submit.prevent="saveAmount"
            >
              <TextField
                v-model="amount"
                class="w-full max-w-sm"
                inputmode="decimal"
                :label="t('settings.notifications.kinds.amount')"
                :hint="t('settings.notifications.kinds.amountHint')"
                :error="amountError"
              />
              <UiButton
                type="submit"
                variant="outline"
                class="max-md:h-11"
                :disabled="setPushSettings.isLoading.value"
              >
                {{ t('settings.notifications.kinds.save') }}
              </UiButton>
            </form>
          </div>
        </template>
      </div>
    </UiCardContent>
  </UiCard>
</template>
