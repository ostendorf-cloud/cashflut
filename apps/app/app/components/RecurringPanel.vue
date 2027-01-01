<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { PaymentRow } from '~/utils/recurring'
const props = defineProps<{ item: PaymentRow; documents: boolean }>()
defineEmits<{ edit: []; remove: []; files: [] }>()
const { t } = useI18n()
const { money, schedule, day } = useFormat()
const localePath = useLocalePath()
const categories = useCategories()
const cost = computed(() => props.item.contract)
const latest = computed(() => props.item.last_booking_on || cost.value?.last_charge_on)
const readOnly = computed(() => props.item.direction === 'cost' && !cost.value)
const history = props.item.person_id || props.item.user_id ? null : usePayments(() => props.item.id, 3)
const session = useSessionStore()
const share = computed(() =>
  cost.value?.space_id === session.household?.id && cost.value
    ? cost.value.my_amount
    : props.item.my_amount && !sameAmount(props.item.my_amount, props.item.full_amount)
      ? props.item.my_amount
      : undefined,
)
</script>
<template>
  <p class="text-xl font-semibold">
    <SignedAmount
      :amount="item.amount_eur ?? item.amount"
      :currency="item.amount_eur ? 'EUR' : item.currency"
      :expense="item.direction === 'cost'"
    />
    <span v-if="item.amount_eur && item.currency !== 'EUR'" class="text-xs text-muted-foreground">{{
      money(item.amount, item.currency)
    }}</span>
  </p>
  <p class="text-sm text-muted-foreground">
    {{ schedule(item) }}
    <template v-if="item.next_due_on">
      · {{ item.direction === 'cost' ? t('recurring.sort.next') : t('recurring.expected') }}
      {{ day(item.next_due_on) }}</template
    >
  </p>
  <div v-if="!readOnly" class="flex flex-wrap gap-2">
    <UiButton @click="$emit('edit')"
      >{{ cost ? t('contracts.edit') : t('recurring.edit')
      }}<span class="sr-only">{{ item.name }}</span></UiButton
    >
    <UiButton v-if="cost && documents" variant="outline" @click="$emit('files')"
      >{{ t('contracts.documents.title') }}<span class="sr-only">{{ item.name }}</span></UiButton
    >
  </div>
  <p v-if="share">
    {{ t('contracts.ownPart', { amount: money(share, item.currency) }) }}
  </p>
  <p v-if="!sameAmount(item.full_amount, item.amount)">
    {{ t('recurring.full') }} · {{ money(item.full_amount, item.currency) }}
  </p>
  <dl
    class="divide-y text-sm [&>div]:flex [&>div]:justify-between [&>div]:gap-4 [&>div]:py-3 [&_dt]:text-muted-foreground [&_dd]:text-right [&_dd]:wrap-anywhere"
  >
    <div v-if="item.account">
      <dt>{{ t('recurring.account') }}</dt>
      <dd>{{ item.account }}</dd>
    </div>
    <div>
      <dt>{{ t('recurring.sort.category') }}</dt>
      <dd>{{ item.category_id ? categories.name(item.category_id) : t('recurring.unsorted') }}</dd>
    </div>
    <div v-if="item.starts_on">
      <dt>{{ t('recurring.since') }}</dt>
      <dd>{{ day(item.starts_on) }}</dd>
    </div>
    <div v-if="latest">
      <dt>{{ t('recurring.lastPayment') }}</dt>
      <dd>{{ day(latest) }}</dd>
    </div>
    <div v-if="cost?.renews_on">
      <dt>{{ t('recurring.renewal') }}</dt>
      <dd>{{ day(cost.renews_on) }}</dd>
    </div>
    <div v-else-if="item.ends_on">
      <dt>{{ t('recurring.ends') }}</dt>
      <dd>{{ day(item.ends_on) }}</dd>
    </div>
  </dl>
  <p v-if="cost?.renewal_months">{{ t('contracts.renews', cost.renewal_months) }}</p>
  <p v-if="cost?.cancel_by">{{ t('contracts.cancelBy', { date: day(cost.cancel_by) }) }}</p>
  <p v-if="cost?.price_note" class="whitespace-pre-line wrap-anywhere">{{ cost.price_note }}</p>
  <p v-for="term in item.amount_changes" :key="term.effective_on">
    {{ day(term.effective_on) }} · {{ money(term.scoped_amount ?? term.amount, item.currency) }}
  </p>
  <p v-if="item.missing_on">{{ t('recurring.missing', { date: day(item.missing_on) }) }}</p>
  <p v-if="item.late">{{ t('people.late') }}</p>
  <p v-if="item.outstanding && item.arrears">
    {{
      t('people.outstanding', {
        amount: money(item.outstanding, item.currency),
        arrears: money(item.arrears, item.currency),
      })
    }}
  </p>
  <section v-if="history" class="space-y-2">
    <h3 class="font-semibold">{{ t('recurring.latest') }}</h3>
    <p v-if="history.status.value === 'pending'">{{ t('states.loading') }}</p>
    <UiButton v-else-if="history.error.value" @click="history.refetch()">{{
      t('states.error.retry')
    }}</UiButton>
    <p v-else-if="!history.data.value?.pages[0]?.items.length">{{ t('payments.empty') }}</p>
    <p
      v-for="row in history.data.value?.pages[0]?.items.slice(0, 3)"
      :key="row.id"
      class="flex flex-wrap justify-between border-b py-2 text-sm"
    >
      {{ day(row.booking_date) }} <SignedAmount :amount="row.amount" :currency="row.currency" />
    </p>
    <NuxtLink class="underline" :to="localePath('/payments/' + item.id)">{{
      t('payments.history')
    }}</NuxtLink>
  </section>
  <UiButton
    v-if="!readOnly"
    variant="ghost"
    class="text-destructive hover:text-destructive"
    @click="$emit('remove')"
    >{{ cost ? t('contracts.delete.action') : t('recurring.remove')
    }}<span class="sr-only">{{ item.name }}</span></UiButton
  >
</template>
