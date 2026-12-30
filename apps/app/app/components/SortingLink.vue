<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
const personal = useSortingQuery(() => session.me?.personal_space_id ?? '')
const shared = useSortingQuery(() => session.household?.id ?? '')
const queries = computed(() => (session.household ? [personal, shared] : [personal]))
const failed = computed(() => queries.value.filter((q) => q.error.value))
const ready = computed(() => queries.value.every((q) => q.status.value === 'success'))
const badge = computed(() =>
  sortingBadge(personal.data.value, session.household ? shared.data.value : undefined),
)
</script>
<template>
  <div class="flex flex-wrap items-center gap-2">
    <UiButton as-child
      ><NuxtLink :to="localePath('/sorting')"
        >{{ t('nav.sorting') }} <span v-if="ready">{{ badge }}</span><UiSkeleton
          v-else-if="!failed.length"
          class="size-4" /></NuxtLink
    ></UiButton>
    <UiButton v-if="failed.length" variant="outline" @click="failed.forEach((q) => q.refetch())">{{
      t('states.error.retry')
    }}</UiButton>
  </div>
</template>
