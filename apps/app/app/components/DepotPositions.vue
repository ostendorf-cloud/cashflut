<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The positions behind the value of a depot, the largest first.
const props = defineProps<{ accountId: string }>()
const { t } = useI18n()
const { money, signedMoney, shares, dateTime } = useFormat()
const positions = usePositionsQuery(() => props.accountId)
const rows = computed(() => positions.data.value?.items ?? [])
const status = useViewState(positions, () => rows.value.length)
const id = useId()
</script>

<template>
  <section :aria-labelledby="id" class="flex min-w-0 flex-col gap-3">
    <h2 :id="id" class="font-semibold">{{ t('positions.title') }}</h2>
    <div v-if="status === 'loading'" role="status" class="flex flex-col gap-3">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
    </div>
    <UiAlert v-if="positions.error.value" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('positions.failed') }}</p>
        <UiButton
          variant="outline"
          size="sm"
          class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          @click="positions.refetch()"
        >
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <p v-if="status === 'empty'" class="text-sm text-muted-foreground">{{ t('positions.empty') }}</p>
    <p v-if="positions.data.value?.more" class="text-sm text-muted-foreground">
      {{ t('positions.more', { count: rows.length }) }}
    </p>
    <ul v-if="rows.length > 0" class="divide-y rounded-lg border" :aria-labelledby="id">
      <li v-for="item in rows" :key="item.id" class="flex min-w-0 flex-col gap-2 p-4">
        <div class="flex flex-wrap items-start justify-between gap-x-4 gap-y-1">
          <h3 class="min-w-0 font-medium break-words">{{ item.name || t('positions.unnamed') }}</h3>
          <p class="font-semibold tabular-nums">{{ money(item.value, item.currency) }}</p>
        </div>
        <dl class="grid grid-cols-2 gap-x-6 gap-y-2 text-sm tabular-nums lg:grid-cols-6">
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.isin') }}</dt>
            <dd class="break-all">{{ item.isin ?? t('positions.unknown') }}</dd>
          </div>
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.shares') }}</dt>
            <dd class="break-all">{{ item.shares ? shares(item.shares) : t('positions.unknown') }}</dd>
          </div>
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.price') }}</dt>
            <dd class="break-words">
              {{ item.current_price ? money(item.current_price, item.currency) : t('positions.unknown') }}
            </dd>
          </div>
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.quoted') }}</dt>
            <dd>{{ item.quoted_at ? dateTime(item.quoted_at) : t('positions.unknown') }}</dd>
          </div>
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.purchase') }}</dt>
            <dd class="break-words">
              {{ item.purchase_price ? money(item.purchase_price, item.currency) : t('positions.unknown') }}
            </dd>
          </div>
          <div class="min-w-0">
            <dt class="text-muted-foreground">{{ t('positions.gain') }}</dt>
            <dd class="break-words">
              {{ item.gain ? signedMoney(item.gain, item.currency) : t('positions.unknown') }}
            </dd>
          </div>
        </dl>
        <p v-if="item.quote_currency" class="text-xs text-muted-foreground">
          {{ t('positions.converted', { currency: item.quote_currency }) }}
        </p>
      </li>
    </ul>
  </section>
</template>
