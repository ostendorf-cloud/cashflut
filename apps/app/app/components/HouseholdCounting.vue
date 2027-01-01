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
function costBreakdown(row: Schemas['HouseholdFigures'], mode: string) {
  const values = {
    amount: money(row.household_fixed ?? '0', row.monthly.currency),
    own: money(amountChange(row.monthly.fixed, row.household_fixed ?? '0'), row.monthly.currency),
  }
  return mode === 'share' ? t('counting.sharedCosts', values) : t('counting.ownCosts', values)
}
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
      <h2 class="text-lg font-semibold">{{ t('counting.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('counting.private') }}</p>
    </div>
    <CustomChoiceTiles
      :key="failedSaves"
      :model-value="data.mode"
      :choices="choices"
      :label="t('counting.title')"
      class="[&_legend]:sr-only [&_input]:size-5 [&_input]:appearance-none [&_input]:rounded-full [&_input]:border-2 [&_input]:border-muted-foreground [&_input:checked]:border-5 [&_input:checked]:border-primary [&_label_span+span]:mt-3 [&_label]:p-5 [&_label]:pb-3 [&_label+div]:px-5 [&_label+div]:pb-5"
      :disabled="saveCounting.isLoading.value"
      @update:model-value="choose"
    >
      <template #actions="{ value }">
        <ul class="grid list-disc gap-2 pl-5 text-sm">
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
    <!-- `aria-live` would stay readable behind an open dialog. The role has no such exception. -->
    <div role="status" aria-atomic="false" class="grid gap-3">
      <h3 class="font-semibold">{{ t('counting.effect') }}</h3>
      <p v-if="data.missing_rate" class="text-sm text-muted-foreground">{{ t('rates.incomplete') }}</p>
      <dl
        v-for="row in data[data.mode]"
        :key="row.monthly.currency"
        class="divide-y rounded-xl border bg-card px-5 tabular-nums"
      >
        <div class="flex items-center justify-between gap-2 py-3">
          <dt class="font-semibold">
            {{ t('counting.worth')
            }}<span class="block text-sm font-normal text-muted-foreground">{{
              data.mode === 'share' ? t('counting.with') : t('counting.without')
            }}</span>
          </dt>
          <dd class="shrink-0 text-lg font-semibold">
            {{ row.net_worth == null ? t('counting.missing') : money(row.net_worth, row.monthly.currency) }}
          </dd>
        </div>
        <div class="flex items-center justify-between gap-2 py-3">
          <dt class="font-semibold">
            {{ t('counting.fixed')
            }}<span class="block text-sm font-normal text-muted-foreground">{{
              costBreakdown(row, data.mode)
            }}</span>
          </dt>
          <dd class="shrink-0 text-lg font-semibold">{{ money(row.monthly.fixed, row.monthly.currency) }}</dd>
        </div>
        <div class="flex items-center justify-between gap-2 py-3">
          <dt class="font-semibold">
            {{ t('counting.remaining')
            }}<span class="block text-sm font-normal text-muted-foreground">{{
              t('counting.after', { amount: money(row.monthly.savings, row.monthly.currency) })
            }}</span>
          </dt>
          <dd class="shrink-0 text-lg font-semibold">
            {{ money(row.monthly.remaining, row.monthly.currency) }}
          </dd>
        </div>
      </dl>
      <p v-if="!data[data.mode].length">{{ t('counting.none') }}</p>
    </div>
    <p class="text-sm text-muted-foreground">{{ t('counting.history') }}</p>
  </section>
</template>
