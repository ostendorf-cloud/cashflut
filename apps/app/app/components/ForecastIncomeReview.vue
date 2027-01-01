<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const props = defineProps<{ currency: string; view: StatisticsView }>()
const { t } = useI18n()
const localePath = useLocalePath()
const accounts = useAccountsQuery()
// The grouped report includes the shared estimates counted in a personal forecast.
const report = useRecurringQuery(() => ({ view: props.view, direction: 'income' as const }))
const scopes = computed(() => {
  const shared = new Set(
    accounts.data.value?.items.filter((a) => a.space.kind === 'household').map((a) => a.id),
  )
  const estimates =
    report.data.value?.groups
      .flatMap((group) => group.items)
      .filter((row) => row.estimate && row.currency === props.currency) ?? []
  return [...new Set(estimates.map((row) => (shared.has(row.account_id) ? 'household' : 'person')))]
})
function retry() {
  void accounts.refetch()
  void report.refetch()
}
</script>
<template>
  <UiButton v-if="accounts.error.value || report.error.value" variant="outline" @click="retry">{{
    t('states.error.retry')
  }}</UiButton>
  <UiSkeleton v-else-if="!accounts.data.value || !report.data.value" class="h-6 w-48" />
  <div v-else class="flex flex-wrap gap-3">
    <NuxtLink
      v-for="scope in scopes"
      :key="scope"
      class="underline"
      :to="localePath({ path: '/contracts', query: { view: scope, currency, suggestions: 'income' } })"
    >
      {{ t('forecast.review')
      }}<template v-if="scopes.length > 1">
        · {{ scope === 'person' ? t('contracts.view.person') : t('counting.home') }}</template
      >
    </NuxtLink>
  </div>
</template>
