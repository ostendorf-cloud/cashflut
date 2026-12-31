<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

// The accounts of the chosen month with what each one counts.
const props = defineProps<{
  groups: ReturnType<typeof useAccountOrder>['groups']['value']
  accounts: Schemas['NetWorthAccount'][]
  currency: string
  title?: string
  text?: string
}>()
const { t } = useI18n()
const localePath = useLocalePath()
const { money, day, signedMoney } = useFormat()
const byId = computed(
  () => new Map(props.groups.flatMap((group) => group.items.map((a) => [a.id, a] as const))),
)
const sections = computed(() => {
  const rows = new Map(props.accounts.map((a) => [a.id, a]))
  const arranged = props.groups
    .map((group) => ({
      id: group.id,
      name: group.name,
      items: group.items.flatMap((account) => {
        const row = rows.get(account.id)
        rows.delete(account.id)
        return row ? [row] : []
      }),
    }))
    .filter((group) => group.items.length)
  if (rows.size) arranged.push({ id: 'historical', name: t('arrange.unsorted'), items: [...rows.values()] })
  return arranged
})
const heading = useId()
</script>

<template>
  <section v-if="accounts.length > 0" class="flex min-w-0 flex-col gap-3" :aria-labelledby="heading">
    <h2 :id="heading" class="font-semibold">{{ title ?? t('netWorth.accounts') }}</h2>
    <p v-if="text" class="text-sm text-muted-foreground">{{ text }}</p>
    <div class="grid min-w-0 gap-4 xl:grid-cols-2">
      <div
        v-for="group in sections"
        :key="group.id"
        :class="sections.length === 1 && 'xl:col-span-2'"
        class="min-w-0 rounded-xl border bg-card"
      >
        <h3 class="p-4 font-medium wrap-anywhere">{{ group.name }}</h3>
        <ul class="divide-y border-t" :class="sections.length === 1 && 'xl:columns-2'">
          <li
            v-for="account in group.items"
            :key="account.id"
            class="relative flex break-inside-avoid flex-wrap items-center justify-between gap-x-3 gap-y-1 px-4 py-3 hover:bg-accent/50"
          >
            <BankLogo compact :account="byId.get(account.id)" />
            <div class="flex min-w-0 flex-1 flex-col gap-1">
              <h3 class="font-medium break-words">
                <!-- The link covers the row. -->
                <NuxtLink
                  :to="localePath(`/accounts/${account.id}`)"
                  class="rounded-sm outline-none after:absolute after:inset-0 focus-visible:ring-[3px] focus-visible:ring-ring/50"
                  >{{ account.name }}</NuxtLink
                >
              </h3>
              <p class="text-sm text-muted-foreground">
                <template v-if="byId.get(account.id)?.institution"
                  >{{ byId.get(account.id)?.institution?.name }} · </template
                >{{ t(`accountKind.${account.kind}`) }}
              </p>
            </div>
            <div v-if="account.amount !== null" class="flex flex-col items-end gap-1 text-right tabular-nums">
              <p class="font-semibold">{{ money(account.amount, currency) }}</p>
              <p v-if="account.change" class="text-sm">
                <span class="sr-only">{{ t('reports.change') }}</span>
                {{ signedMoney(account.change, currency) }}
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
      </div>
    </div>
  </section>
</template>
