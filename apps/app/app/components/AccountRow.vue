<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { TriangleAlert } from '@lucide/vue'
import type { Account } from '@cashflut/api-client'

// One account in the list: its balance and, for a household account, the own part of it.
const props = defineProps<{ compact?: boolean; account: Account; to: string; manager: string | null }>()
const { t } = useI18n()
const { money, percent, day } = useFormat()

const shared = computed(() => props.account.space.kind === 'household')
const subtitle = computed(() =>
  accountSubtitle(
    props.account,
    shared.value && !props.compact ? t('arrange.household') : '',
    props.manager ? t('accounts.managedBy', { name: props.manager }) : '',
  ),
)
const broken = computed(
  () => props.account.connection_state === 'expired' || props.account.connection_state === 'revoked',
)
const euro = 'EUR'
</script>

<template>
  <li
    :class="compact ? 'flex-nowrap! items-center! gap-x-2! px-0!' : 'min-h-20'"
    class="relative flex flex-wrap items-start justify-between gap-x-4 gap-y-2 p-4 hover:bg-accent/50"
  >
    <div class="flex min-w-0 gap-3" :class="compact ? 'items-center' : 'items-start'">
      <BankLogo :compact="compact" :account="account" />
      <div class="flex min-w-0 flex-col gap-1">
        <h3 class="font-medium break-words">
          <!-- The link covers the row. -->
          <NuxtLink
            :to="to"
            class="rounded-sm outline-none after:absolute after:inset-0 focus-visible:ring-[3px] focus-visible:ring-ring/50"
            >{{ account.name }}</NuxtLink
          >
        </h3>
        <p v-if="subtitle" class="text-sm text-muted-foreground">
          {{ subtitle }}
        </p>
        <p v-if="broken" class="flex items-center gap-1.5 text-sm text-destructive">
          <TriangleAlert class="size-4" aria-hidden="true" />
          {{ t('accounts.consentEnded') }}
        </p>
      </div>
    </div>
    <div
      :class="compact && 'shrink-0 max-w-[48%]'"
      class="flex flex-col items-end gap-1 text-right tabular-nums"
    >
      <template v-for="entry in account.balances" :key="entry.currency">
        <p v-if="entry.currency === 'XXX'">{{ t('arrange.missing') }}</p>
        <template v-else-if="entry.balance">
          <p class="font-semibold">
            {{
              money(
                signedBalance(account, entry.balance.amount_eur ?? entry.balance.amount),
                entry.balance.amount_eur ? euro : entry.currency,
              )
            }}
          </p>
          <p v-if="entry.balance.amount_eur && entry.currency !== euro" class="text-xs text-muted-foreground">
            {{ money(signedBalance(account, entry.balance.amount), entry.currency) }}
          </p>
          <p v-if="!compact" class="text-xs text-muted-foreground">
            {{ t('accounts.asOf', { date: day(entry.balance.as_of) }) }}
          </p>
          <ValuationNote :valuation="account.valuation" />
        </template>
        <p v-else class="text-sm text-muted-foreground">
          {{ t('accounts.noBalance', { currency: entry.currency }) }}
        </p>
        <p
          v-if="entry.state && entry.state !== 'supplied' && (!entry.balance || entry.state === 'missing')"
          class="text-xs text-muted-foreground"
        >
          {{ t(`balanceState.${entry.state}`, { currency: entry.currency }) }}
        </p>
        <template v-if="shared && !compact">
          <p class="text-sm">
            {{ t('accounts.ownShare', { percent: percent(account.my_share_percent) }) }}
            <template v-if="entry.my_balance !== null && entry.currency !== 'XXX'">
              ·
              {{
                t('accounts.ownPart', {
                  amount: money(
                    signedBalance(account, entry.my_balance_eur ?? entry.my_balance),
                    entry.my_balance_eur ? euro : entry.currency,
                  ),
                })
              }}
            </template>
          </p>
          <p v-if="!isZeroPercent(account.unassigned_percent)" class="text-sm text-muted-foreground">
            {{ t('accounts.unassigned', { percent: percent(account.unassigned_percent) }) }}
          </p>
        </template></template
      >
    </div>
  </li>
</template>
