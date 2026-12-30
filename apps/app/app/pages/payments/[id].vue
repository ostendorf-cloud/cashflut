<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Transaction } from '@cashflut/api-client'
const { t } = useI18n()
const { day } = useFormat()
const { titleOf } = useTitle()
const route = useRoute()
const localePath = useLocalePath()
const id = computed(() => String(route.params.id))
const query = usePayments(id)
const rows = computed(() => query.data.value?.pages.flatMap((page) => page.items) ?? [])
const status = computed(() => pickViewStatus(query.status.value, rows.value.length))
const accounts = useAccountsQuery()
const adding = ref(false)
const selected = ref<Transaction | null>(null)
function close() {
  adding.value = false
  selected.value = null
}
watch(id, close)
useHead({ title: () => t('payments.history') })
</script>
<template>
  <ViewFrame
    :title="t('payments.history')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('payments.empty')"
    :empty-text="t('payments.hint')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton variant="outline" as-child
        ><NuxtLink :to="localePath('/contracts')">{{ t('contracts.title') }}</NuxtLink></UiButton
      >
      <UiButton :aria-expanded="adding" @click="adding ? close() : (adding = true)">{{
        t('payments.add')
      }}</UiButton>
    </template>
    <template #filters>
      <section v-if="adding" class="grid min-w-0 max-w-3xl gap-3">
        <BookingSelect v-model="selected" />
        <PaymentPicker
          v-if="selected"
          :key="selected.id"
          :booking="selected"
          :accounts="accounts.data.value?.items ?? []"
          :target="id"
          @saved="close"
        />
      </section>
    </template>
    <ul class="divide-y rounded-lg border">
      <li v-for="row in rows" :key="row.id">
        <NuxtLink
          class="flex flex-wrap justify-between gap-2 p-4"
          :to="localePath('/transactions/' + row.id)"
        >
          <span class="min-w-0 wrap-anywhere underline"
            >{{ titleOf(row) }} · {{ day(row.booking_date) }} · {{ row.account_name }}</span
          >
          <SignedAmount :amount="row.amount" :currency="row.currency" :transfer="row.own_transfer" />
        </NuxtLink>
      </li>
    </ul>
    <UiButton
      v-if="query.hasNextPage.value"
      variant="outline"
      :disabled="query.isLoading.value"
      @click="query.loadNextPage()"
      >{{ t('transactions.more') }}</UiButton
    >
  </ViewFrame>
</template>
