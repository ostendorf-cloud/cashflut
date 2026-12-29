<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { CircleAlert, CircleCheck } from '@lucide/vue'

// The connections to Parqet and the steps that lead to one. It loads apart from the banks, so that a
// failure here hides none of them.
defineProps<{ now: number }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const textOf = useErrorText()
const depots = useDepotsQuery()
const rows = computed(() => depots.data.value?.items ?? [])

// The return from Parqet says in the address how it went.
const result = computed(() => parseDepotResult(route.query.depot))
function dismiss() {
  const query = { ...route.query }
  delete query.depot
  void router.replace({ query })
}
</script>

<template>
  <section aria-labelledby="depots-title" class="flex min-w-0 flex-col gap-4">
    <div class="flex flex-col gap-1">
      <h2 id="depots-title" class="font-semibold">{{ t('depots.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('depots.text', { product }) }}</p>
    </div>
    <UiAlert
      v-if="result"
      :variant="result === 'connected' ? 'default' : 'destructive'"
      :role="result === 'connected' ? 'status' : 'alert'"
    >
      <CircleCheck v-if="result === 'connected'" aria-hidden="true" />
      <CircleAlert v-else aria-hidden="true" />
      <UiAlertTitle>{{ t(`depots.result.${result}.title`) }}</UiAlertTitle>
      <UiAlertDescription>
        <p>{{ t(`depots.result.${result}.text`) }}</p>
        <UiButton
          variant="outline"
          size="sm"
          class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          @click="dismiss"
        >
          {{ t('consentResult.dismiss') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <UiAlert v-if="depots.error.value" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ textOf(depots.error.value) }}</p>
        <UiButton
          variant="outline"
          size="sm"
          class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          @click="depots.refetch()"
        >
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <div v-if="depots.status.value === 'pending'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-32" />
    </div>
    <template v-if="depots.data.value">
      <ul v-if="rows.length > 0" class="divide-y rounded-lg border bg-card">
        <DepotCard v-for="item in rows" :key="item.id" :connection="item" :now="now" />
      </ul>
      <DepotSetup :redirect-url="depots.data.value.redirect_url" :another="rows.length > 0" />
    </template>
  </section>
</template>
