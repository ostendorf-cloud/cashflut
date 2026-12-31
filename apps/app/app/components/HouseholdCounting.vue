<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

const props = defineProps<{ accounts: Schemas['Account'][] }>()
const { t } = useI18n()
const { money, percent } = useFormat()
const { data, isLoading, error, refetch } = useHouseholdCounting()
const { saveCounting } = useMutations()
const notify = useNotify()
const failedSaves = ref(0)
const shares = computed(() =>
  [...new Set(props.accounts.map((a) => percent(a.my_share_percent)))].join(' · '),
)
const choices = computed(() => [
  { value: 'contributions', label: t('counting.payments'), description: t('counting.paymentsHint') },
  { value: 'share', label: t('counting.share'), description: t('counting.shareHint') },
])
async function choose(mode?: string) {
  if (
    (mode !== 'share' && mode !== 'contributions') ||
    mode === data.value?.mode ||
    saveCounting.isLoading.value
  )
    return
  try {
    await saveCounting.mutateAsync({ mode })
  } catch (e) {
    failedSaves.value++
    notify.failure(e)
  }
}
</script>
<template>
  <UiSkeleton v-if="isLoading" class="h-48" />
  <UiButton v-else-if="error" @click="refetch()">{{ t('states.error.retry') }}</UiButton>
  <section v-else-if="data" class="grid min-w-0 gap-4">
    <div>
      <h2 class="text-xl font-semibold">{{ t('counting.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('counting.private') }}</p>
    </div>
    <CustomChoiceTiles
      :key="failedSaves"
      :model-value="data.mode"
      :choices="choices"
      :label="t('counting.title')"
      class="[&_legend]:sr-only"
      :disabled="saveCounting.isLoading.value"
      @update:model-value="choose"
    >
      <template #actions="{ value }">
        <ul class="grid list-disc gap-1 pl-5 text-sm">
          <template v-if="value === 'contributions'"
            ><li>{{ t('counting.spending') }}</li>
            <li>{{ t('counting.excluded') }}</li>
            <li>{{ t('counting.household') }}</li></template
          >
          <template v-else
            ><li>{{ t('counting.costs') }} {{ shares }}</li>
            <li>{{ t('counting.balances') }} {{ shares }}</li>
            <li>{{ t('counting.once') }}</li></template
          >
        </ul>
      </template>
    </CustomChoiceTiles>
    <div aria-live="polite" class="grid gap-3">
      <h3 class="font-semibold">{{ t('counting.effect') }}</h3>
      <dl
        v-for="row in data[data.mode]"
        :key="row.monthly.currency"
        class="divide-y rounded-xl border bg-card px-5 tabular-nums"
      >
        <div class="flex items-center justify-between gap-2 py-3">
          <dt>
            {{ t('counting.worth')
            }}<span class="block text-sm text-muted-foreground">{{
              data.mode === 'share' ? t('counting.with') : t('counting.without')
            }}</span>
          </dt>
          <dd class="shrink-0 font-semibold">
            {{ row.net_worth == null ? t('counting.missing') : money(row.net_worth, row.monthly.currency) }}
          </dd>
        </div>
        <div class="flex items-center justify-between gap-2 py-3">
          <dt>
            {{ t('counting.fixed')
            }}<span class="block text-sm text-muted-foreground">{{
              data.mode === 'share' ? t('counting.sharedCosts') : t('counting.ownCosts')
            }}</span>
          </dt>
          <dd class="shrink-0 font-semibold">{{ money(row.monthly.fixed, row.monthly.currency) }}</dd>
        </div>
        <div class="flex items-center justify-between gap-2 py-3">
          <dt>
            {{ t('counting.remaining')
            }}<span class="block text-sm text-muted-foreground">{{
              t('counting.after', { amount: money(row.monthly.savings, row.monthly.currency) })
            }}</span>
          </dt>
          <dd class="shrink-0 font-semibold">{{ money(row.monthly.remaining, row.monthly.currency) }}</dd>
        </div>
      </dl>
      <p v-if="!data[data.mode].length">{{ t('counting.none') }}</p>
    </div>
    <p class="text-sm text-muted-foreground">{{ t('counting.history') }}</p>
  </section>
</template>
