<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The accounts of the chosen month with what each one counts.
defineProps<{
  order: string[]
  accounts: Schemas['NetWorthAccount'][]
  currency: string
  title?: string
  text?: string
}>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money, day, signedMoney } = useFormat()
const catalog = useAccountsQuery()
const byId = computed(() => new Map(catalog.data.value?.items.map((a) => [a.id, a])))
const heading = useId()
</script>

<template>
  <section v-if="accounts.length > 0" class="flex min-w-0 flex-col gap-3" :aria-labelledby="heading">
    <h2 :id="heading" class="font-semibold">{{ title ?? t('netWorth.accounts') }}</h2>
    <p v-if="text" class="text-sm text-muted-foreground">{{ text }}</p>
    <ul class="grid rounded-lg border bg-card xl:grid-cols-2">
      <li
        v-for="account in orderedRows(accounts, order)"
        :key="account.id"
        class="relative flex border-b flex-wrap items-center justify-between gap-x-4 gap-y-1 p-4 hover:bg-accent/50"
      >
        <BankLogo :account="byId.get(account.id)" />
        <div class="flex min-w-0 flex-1 flex-col gap-1">
          <h3 class="font-medium break-words">
            <!-- The link covers the row. -->
            <NuxtLink
              :to="localePath(`/accounts/${account.id}`)"
              class="rounded-sm outline-none after:absolute after:inset-0 focus-visible:ring-[3px] focus-visible:ring-ring/50"
              >{{ account.name }}</NuxtLink
            >
          </h3>
          <p class="text-sm text-muted-foreground">{{ t(`accountKind.${account.kind}`) }}</p>
        </div>
        <div v-if="account.amount !== null" class="flex flex-col items-end gap-1 text-right tabular-nums">
          <p class="font-semibold">{{ money(account.amount, currency) }}</p>
          <p v-if="account.change" class="text-sm">
            <span class="sr-only">{{ t('reports.change') }}</span> {{ signedMoney(account.change, currency) }}
          </p>
          <p
            v-if="account.valuation?.source === 'depot' && account.valuation.as_of"
            class="text-xs text-muted-foreground"
          >
            {{ t('accounts.asOf', { date: day(account.valuation.as_of) }) }}
          </p>
          <ValuationNote :valuation="account.valuation" />
        </div>
        <p v-else class="text-sm text-muted-foreground">{{ t('netWorth.noBalance') }}</p>
      </li>
    </ul>
  </section>
</template>
