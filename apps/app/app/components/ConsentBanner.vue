<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { Clock, TriangleAlert } from '@lucide/vue'

// Names the own banks whose consent ends soon or has ended. It cannot be dismissed. The page Bank
// access says it on the cards, so the banner is not there.
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const { dateTime } = useFormat()
const now = useNow()
defineProps<{ overview?: boolean }>()
const consent = useConsent()
const connections = useConnectionsQuery()

const notices = computed(() => {
  if (route.path.replace(/\/$/, '') === localePath('/connections')) return []
  if (connections.status.value !== 'success') return []
  return (connections.data.value?.items ?? []).flatMap((connection) => {
    const notice = consentNotice(connection, now.value)
    return notice ? [{ connection, notice }] : []
  })
})
const count = defineModel<number>('count')
watchEffect(() => {
  count.value = notices.value.length
})
</script>

<template>
  <UiSkeleton v-if="overview && connections.status.value === 'pending'" class="h-10" />
  <div v-else-if="overview && connections.error.value">
    <NuxtLink class="underline" :to="localePath('/connections')">{{ t('banks.consent.action') }}</NuxtLink>
    <UiButton @click="connections.refetch()">{{ t('states.error.retry') }}</UiButton>
  </div>
  <template v-else-if="overview">
    <template v-for="{ connection, notice } in notices" :key="connection.id">
      <button
        v-if="notice === 'ended'"
        type="button"
        class="w-full text-left"
        :disabled="consent.busy.value"
        @click="consent.start(connection.id)"
      >
        <AttentionRow :title="t('banks.connections.renew')" :detail="connection.bank_name">
          <template #mark
            ><span
              class="inline-flex size-9 shrink-0 items-center justify-center rounded-[9px] bg-destructive/18 text-destructive"
              aria-hidden="true"
              ><Clock class="size-[18px]" /></span
          ></template>
        </AttentionRow>
      </button>
      <NuxtLink v-else class="block" :to="localePath('/connections')"
        ><AttentionRow
          :title="t('banks.consent.action')"
          :detail="
            t('banks.consent.ending', {
              bank: connection.bank_name,
              time: dateTime(connection.consent_expires_at!),
            })
          "
        >
          <template #mark
            ><span
              class="inline-flex size-9 shrink-0 items-center justify-center rounded-[9px] bg-(--category-amber-background) text-(--category-amber)"
              aria-hidden="true"
              ><Clock class="size-[18px]" /></span
          ></template> </AttentionRow
      ></NuxtLink>
    </template>
  </template>
  <section v-else-if="notices.length > 0" class="mb-6" :aria-label="t('banks.consent.label')">
    <UiAlert role="note">
      <TriangleAlert aria-hidden="true" />
      <UiAlertDescription>
        <p v-for="{ connection, notice } in notices" :key="connection.id" class="break-words">
          {{
            notice === 'ending' && connection.consent_expires_at
              ? t('banks.consent.ending', {
                  bank: connection.bank_name,
                  time: dateTime(connection.consent_expires_at),
                })
              : t('banks.consent.ended', { product, bank: connection.bank_name })
          }}
        </p>
        <NuxtLink :to="localePath('/connections')" class="inline-block py-1 underline underline-offset-4">
          {{ t('banks.consent.action') }}
        </NuxtLink>
      </UiAlertDescription>
    </UiAlert>
  </section>
</template>
