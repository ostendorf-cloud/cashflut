<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account } from '@cashflut/api-client'
defineProps<{ rows: Account[] }>()
const { t } = useI18n()
const { money } = useFormat()
const { setAccountEnabled } = useMutations()
const notify = useNotify()
const all = useConnectedAccountsQuery()
async function change(row: Account, enabled: boolean) {
  try {
    await setAccountEnabled.mutateAsync({ id: row.id, parent: row.connection_id, enabled })
  } catch (error) {
    notify.failure(error)
  }
}
</script>
<template>
  <section class="space-y-3">
    <h3 class="font-semibold">{{ t('links.accounts') }}</h3>
    <p class="text-sm text-muted-foreground">{{ t('links.history') }}</p>
    <ul class="divide-y">
      <li v-for="row in rows" :key="row.id" class="flex items-center gap-3 py-3 text-sm">
        <div class="min-w-0 flex-1 wrap-anywhere">
          <p class="font-medium">{{ row.name }}</p>
          <p class="text-muted-foreground">
            {{ t(`accountKind.${row.kind}`) }} {{ row.iban ? ' · …' + row.iban.slice(-4) : '' }}
          </p>
          <p v-if="row.counterpart_id" class="text-destructive">
            {{
              t('links.same', { name: all.data.value?.items.find((i) => i.id === row.counterpart_id)?.name })
            }}
          </p>
        </div>
        <div class="text-right tabular-nums">
          <p v-for="b in row.balances" :key="b.currency">
            {{ b.balance ? money(b.balance.amount, b.currency) : '—' }}
          </p>
        </div>
        <UiSwitch
          :aria-label="row.name"
          :model-value="row.enabled"
          :disabled="setAccountEnabled.isLoading.value"
          @update:model-value="change(row, $event)"
        />
      </li>
    </ul>
  </section>
</template>
