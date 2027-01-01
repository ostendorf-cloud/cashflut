<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
const emit = defineEmits<{ show: [id: string] }>()
const { t } = useI18n()
const { day, money } = useFormat()
const area = useRepaymentArea()
const { open, proposals, settings } = useRepaymentLists()
const { save, busy, failure } = useRepaymentAction()
const lists = [open, proposals, settings]
const failed = computed(() => lists.some((l) => l.error.value))
const pending = computed(() => lists.some((l) => !l.data.value))
const purchases = computed(() => open.data.value?.pages.flatMap((p) => p.items) ?? [])
const suggestions = computed(() => proposals.data.value?.pages.flatMap((p) => p.items) ?? [])
const rules = computed(() => settings.data.value?.pages.flatMap((p) => p.items) ?? [])
const remove = ref<Schemas['RepaymentRule']>()
const confirming = ref(false)
function discard(s: Schemas['RepaymentSetting']) {
  if (!s.recipient) return
  remove.value = { space_id: s.space_id, recipient: s.recipient, payer: null }
  confirming.value = true
}
const euro = 'EUR'
</script>
<template>
  <div class="grid min-w-0 gap-3">
    <UiButton v-if="failed" variant="outline" @click="lists.forEach((l) => l.refetch())">{{
      t('states.error.retry')
    }}</UiButton>
    <UiSkeleton v-else-if="pending" class="h-24" />
    <template v-else>
      <p v-if="failure" role="alert">{{ failure }} {{ t('repayment.retry') }}</p>
      <h3 class="font-semibold">{{ t('repayment.open') }}</h3>
      <ExcludedBookings :count="open.data.value?.pages[0]?.excluded_bookings" />
      <p v-if="!purchases.length">{{ t('repayment.empty') }}</p>
      <p v-for="total in open.data.value?.pages[0]?.totals" :key="total.currency">
        {{ money(total.amount, total.currency) }}
      </p>
      <div v-for="item in purchases" :key="item.id">
        <UiButton class="h-auto max-w-full whitespace-normal" variant="outline" @click="emit('show', item.id)"
          >{{ item.recipient || t('repayment.unnamed') }} · {{ day(item.booking_date) }} ·
          {{ area(item.space_id) }}</UiButton
        >
        <p>
          {{
            t('repayment.due', {
              payer: item.payer,
              days: item.age_days,
              remaining: money(
                item.remaining_eur ?? item.remaining,
                item.remaining_eur ? euro : item.currency,
              ),
              booked: money(item.booked_eur ?? item.booked, item.booked_eur ? euro : item.currency),
            })
          }}
        </p>
        <p v-if="item.booked_eur && item.currency !== euro" class="text-sm text-muted-foreground">
          {{ money(item.booked, item.currency) }}
        </p>
      </div>
      <UiButton v-if="open.hasNextPage.value" variant="outline" @click="open.loadNextPage()">{{
        t('transactions.more')
      }}</UiButton>
      <h3 class="font-semibold">{{ t('repayment.proposals') }}</h3>
      <p v-if="!suggestions.length">{{ t('repayment.none') }}</p>
      <div v-for="s in suggestions" :key="s.id" class="grid gap-2">
        <UiButton variant="outline" @click="emit('show', s.id)"
          >{{ s.payer || t('repayment.unnamed') }} · {{ day(s.booking_date) }} ·
          {{ money(s.amount, s.currency) }}</UiButton
        >
        <UiButton
          v-for="(part, i) in s.allocation.parts"
          :key="part.purchase_id"
          variant="ghost"
          class="h-auto max-w-full whitespace-normal"
          @click="emit('show', part.purchase_id)"
          ><span>{{ part.recipient || t('repayment.unnamed') }} · {{ day(part.booking_date) }}</span
          >{{ t('repayment.purchase', { index: i + 1, amount: money(part.amount, s.currency) }) }}</UiButton
        >
        <UiButton :disabled="busy" @click="save({ kind: 'confirm', input: s })">{{
          t('repayment.confirm', { area: area(s.allocation.space_id) })
        }}</UiButton>
      </div>
      <UiButton v-if="proposals.hasNextPage.value" variant="outline" @click="proposals.loadNextPage()">{{
        t('transactions.more')
      }}</UiButton>
      <h3 class="font-semibold">{{ t('repayment.settings') }}</h3>
      <p>{{ t('repayment.autoHint') }}</p>
      <div v-for="s in rules" :key="s.id" class="flex flex-wrap items-center gap-2">
        <span>{{ area(s.space_id) }} · {{ s.recipient ? s.recipient + ' → ' : '' }}{{ s.payer }}</span>
        <UiButton v-if="s.recipient" variant="outline" :disabled="busy" @click="discard(s)">{{
          t('repayment.delete')
        }}</UiButton>
        <template v-else>
          <span>{{ t('repayment.history', { count: s.confirmations }) }}</span>
          <UiSwitch
            :model-value="s.enabled"
            :aria-label="t('repayment.automaticSwitch', { payer: s.payer, area: area(s.space_id) })"
            :disabled="busy || (!s.enabled && s.confirmations < 3)"
            @update:model-value="
              (enabled: boolean) =>
                !busy && save({ kind: 'payer', input: { space_id: s.space_id, payer: s.payer, enabled } })
            "
          />
        </template>
      </div>
      <UiButton v-if="settings.hasNextPage.value" variant="outline" @click="settings.loadNextPage()">{{
        t('transactions.more')
      }}</UiButton>
      <ConfirmDialog
        v-model:open="confirming"
        :title="t('repayment.delete')"
        :description="t('repayment.deleteHint')"
        :confirm-label="t('repayment.delete')"
        @confirm="remove && save({ kind: 'rule', input: remove })"
      />
    </template>
  </div>
</template>
