<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { DepotConnection } from '@cashflut/api-client'

// The portfolios behind a connection with each of their parts.
const props = defineProps<{ connection: DepotConnection }>()
const { t } = useI18n()
const textOf = useErrorText()
const session = useSessionStore()
const portfolios = useDepotPortfoliosQuery(props.connection.id)
const accounts = useAccountsQuery()
const rows = computed(() => portfolios.data.value?.items ?? [])
const own = computed(() => accounts.data.value?.items ?? [])
const error = computed(() => portfolios.error.value ?? accounts.error.value)
const loading = computed(() => portfolios.status.value === 'pending' || accounts.status.value === 'pending')
const ready = computed(() => !!portfolios.data.value && !!accounts.data.value)
const id = useId()

function retry() {
  if (portfolios.error.value || !error.value) void portfolios.refetch()
  if (accounts.error.value) void accounts.refetch()
}
</script>

<template>
  <section class="flex min-w-0 flex-col gap-4 border-t pt-4" :aria-labelledby="id">
    <div class="flex flex-col gap-1">
      <h4 :id="id" class="font-medium">{{ t('depots.map.title') }}</h4>
      <p class="text-sm text-muted-foreground">{{ t('depots.map.text') }}</p>
      <p class="text-sm text-muted-foreground">{{ t('depots.map.savingsHint') }}</p>
    </div>
    <UiAlert v-if="error" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ textOf(error) }}</p>
        <UiButton
          variant="outline"
          size="sm"
          class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          @click="retry"
        >
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <div v-else-if="loading" role="status" class="flex flex-col gap-3">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton v-for="n in 2" :key="n" class="h-20" />
    </div>
    <template v-if="ready">
      <div v-if="rows.length === 0" class="flex flex-col items-start gap-3">
        <p class="text-sm text-muted-foreground">{{ t('depots.map.empty') }}</p>
        <UiButton
          variant="outline"
          class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          @click="retry"
        >
          {{ t('states.error.retry') }}
        </UiButton>
      </div>
      <div v-for="portfolio in rows" :key="portfolio.id" class="flex min-w-0 flex-col gap-2">
        <h5 class="text-sm font-medium break-words">{{ portfolio.name || t('depots.map.unnamed') }}</h5>
        <ul class="divide-y rounded-md border">
          <DepotPartRow
            v-for="part in portfolio.parts"
            :key="part.id"
            :connection="connection"
            :portfolio-id="portfolio.id"
            :part="part"
            :accounts="accountsFor(part, own, session.me?.id ?? '')"
          />
        </ul>
      </div>
    </template>
  </section>
</template>
