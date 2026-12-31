<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The counterparties with the most spending in the chosen month.
const props = defineProps<{
  recipients?: Schemas['StatisticsRecipient'][]
  counterparties: Schemas['StatisticsCounterparty'][]
  currency: string
  choice: StatisticsChoice
}>()
const localePath = useLocalePath()
const { t } = useI18n()
const { money, monthName } = useFormat()
const { list } = useStatisticsLinks(() => props.choice)

const rows = computed(() => {
  const lengths = barLengths(props.counterparties.map((item) => item.spent))
  return props.counterparties.map((item, index) => {
    const text = money(item.spent, props.currency)
    return {
      name: item.name,
      zero: sameAmount(item.spent, '0'),
      text,
      length: lengths[index]!,
      to: list(figureFilter('spending', props.choice.month, { counterparty: item.name })),
      label: t('statistics.open', { name: item.name, month: monthName(props.choice.month), amount: text }),
    }
  })
})
</script>

<template>
  <section class="flex min-w-0 flex-col gap-3" aria-labelledby="statistics-counterparties">
    <h2 id="statistics-counterparties" class="font-semibold">{{ t('statistics.counterparties.title') }}</h2>
    <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
      {{ t('statistics.counterparties.empty') }}
    </p>
    <ul v-else class="divide-y rounded-lg border bg-card" :aria-label="t('statistics.counterparties.title')">
      <li v-for="item in rows" :key="item.name" class="flex flex-col gap-2 p-4">
        <div class="flex flex-wrap items-baseline justify-between gap-x-4">
          <p class="min-w-0 font-medium break-words">
            <CustomMark :color-key="item.name" :initials="item.name.slice(0, 1)" /> {{ item.name }}
          </p>
          <p class="font-semibold">
            <span v-if="item.zero">{{ item.text }}</span><StatisticsAmount
              v-else
              :to="item.to"
              :label="item.label"
              >{{ item.text }}</StatisticsAmount
            >
          </p>
        </div>
        <StatisticsBar :length="item.length" />
      </li>
    </ul>
    <p class="text-sm text-muted-foreground">{{ t('statistics.counterparties.note') }}</p>
  </section>
  <section v-if="recipients?.length" class="grid min-w-0 gap-3">
    <h2 class="font-semibold">{{ t('recipient.title') }}</h2>
    <template v-for="side in ['income', 'spending'] as const" :key="side">
      <template v-if="recipients.some((r) => r.side === side)">
        <h3 class="font-medium">{{ t(`statistics.figure.${side}`) }}</h3>
        <ul class="divide-y rounded-lg border">
          <li v-for="r in recipients.filter((row) => row.side === side)" :key="r.transaction_id">
            <NuxtLink
              class="flex flex-wrap justify-between gap-2 p-4"
              :to="{
                path: localePath('/recipients/' + r.transaction_id),
                query: { view: choice.view, from: choice.month, to: choice.month, side, currency },
              }"
            >
              <span class="min-w-0 wrap-anywhere underline"
                ><CustomMark :color-key="r.name" :initials="r.name.slice(0, 1)" /> {{ r.name }}</span
              ><span v-if="r.count" class="grow text-sm text-muted-foreground">{{
                t('reports.payments', r.count)
              }}</span>
              <SignedAmount :amount="r.total" :currency="currency" />
            </NuxtLink>
          </li>
        </ul>
      </template>
    </template>
  </section>
</template>
