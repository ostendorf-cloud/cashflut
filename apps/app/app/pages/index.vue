<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const localePath = useLocalePath()
const { money, day } = useFormat()
useHead({ title: () => t('nav.overview') })
const overview = useOverviewQuery()
const options = ref(false)
const currencies = computed(() => overview.data.value?.currencies ?? [])
const status = useViewState(overview, () => overview.data.value?.defaults.length ?? 0)
</script>
<template>
  <ViewFrame
    :title="t('nav.overview')"
    :status="status"
    :error="overview.error.value"
    :empty-title="t('overview.empty')"
    :empty-text="t('overview.choose')"
    @retry="overview.refetch()"
  >
    <template #actions
      ><UiButton v-if="overview.data.value?.defaults.length" variant="outline" @click="options = true">{{
        t('overview.options')
      }}</UiButton></template
    >
    <template #dialogs
      ><OverviewOptions
        v-if="options && overview.data.value"
        v-model:open="options"
        :data="overview.data.value"
    /></template>
    <template #empty-action>
      <div class="flex flex-wrap gap-3">
        <UiButton as-child
          ><NuxtLink :to="localePath('/bank-access')">{{ t('accounts.empty.action') }}</NuxtLink></UiButton
        >
        <UiButton variant="outline" as-child
          ><NuxtLink :to="localePath('/accounts')">{{ t('nav.accounts') }}</NuxtLink></UiButton
        >
      </div>
    </template>
    <section v-if="overview.data.value" class="space-y-4">
      <h2 class="text-xl font-semibold">{{ t('overview.left') }}</h2>
      <p v-if="!currencies.length">{{ t('overview.noneSelected') }}</p>
      <p v-else>{{ t('overview.through', { date: day(overview.data.value.cutoff) }) }}</p>
      <p v-if="currencies.length && overview.data.value.fallback">{{ t('overview.fallback') }}</p>
      <div v-for="group in currencies" :key="group.currency" class="rounded-lg border bg-card p-4 space-y-3">
        <p class="text-3xl font-semibold tabular-nums wrap-anywhere">
          {{
            group.remaining
              ? money(group.remaining, group.currency)
              : t('overview.unavailable', { currency: group.currency })
          }}
        </p>
        <OverviewWarning
          v-for="line in group.lines.filter((item) => !item.amount)"
          :key="line.account_id"
          :line="line"
        />
        <details v-if="group.lines.some((item) => item.amount)">
          <summary class="cursor-pointer py-3 font-medium">{{ t('overview.breakdown') }}</summary>
          <ul class="divide-y">
            <li
              v-for="(line, index) in group.lines.filter((item) => item.amount)"
              :key="index"
              class="flex flex-wrap justify-between gap-2 py-3"
            >
              <div class="min-w-0 wrap-anywhere">
                <NuxtLink
                  class="underline"
                  :to="
                    localePath(
                      line.kind === 'balance'
                        ? `/accounts/${line.account_id}`
                        : { path: '/contracts', query: { account_id: line.account_id } },
                    )
                  "
                  >{{ line.name }}</NuxtLink
                >
                <p class="text-sm text-muted-foreground">
                  {{ t(`overview.kind.${line.kind}`) }} {{ line.due && day(line.due) }}
                  <strong v-if="line.late">{{ t('people.late') }}</strong>
                </p>
              </div>
              <span v-if="line.amount" class="tabular-nums">{{ money(line.amount, group.currency) }}</span>
            </li>
          </ul>
        </details>
      </div>
    </section>
    <OverviewCards v-if="overview.data.value" :upcoming="overview.data.value.upcoming" />
  </ViewFrame>
</template>
