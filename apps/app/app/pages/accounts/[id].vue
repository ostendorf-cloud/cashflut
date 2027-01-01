<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../../shared/product'

import { ArrowLeft } from '@lucide/vue'
import type { AccountKind, AccountInput, Transaction } from '@cashflut/api-client'

const { t } = useI18n()
const { titleOf } = useTitle()
const route = useRoute()
const localePath = useLocalePath()
const session = useSessionStore()
const notify = useNotify()
const { money, signedMoney, day, dateTime } = useFormat()
const { updateAccount, deleteAccount, removeTransaction } = useMutations()

const id = computed(() => String(route.params.id))
const query = useAccountQuery(id)
const account = computed(() => query.data.value)
const manager = computed(() => account.value?.managed_by.user_id === session.me?.id)
const canEnter = computed(() => {
  const a = account.value
  return a && !a.connected && !a.valuation?.linked && a.balances.length === 1 && !a.currency_defaulted
})
const notFound = computed(() => !account.value && isNotFound(query.error.value))
const status = computed<ViewStatus>(() => {
  if (notFound.value) return 'empty'
  return pickViewStatus(query.status.value, account.value ? 1 : 0)
})
const title = computed(() => account.value?.name ?? t('account.title'))
useHead({ title })

const filters = computed(() => ({ ...noFilters, account_id: id.value }))
const transactions = useTransactionsQuery(filters)
const rows = computed(() => transactions.data.value?.pages.flatMap((page) => page.items) ?? [])
const rowStatus = computed(() => pickViewStatus(transactions.status.value, rows.value.length))

const pending = usePendingQuery(filters)
const pendingRows = computed(() => pending.data.value?.items ?? [])
const correcting = ref<Transaction | null>(null)
const grouping = ref<Transaction | null>(null)

const editOpen = ref(false)
const name = ref('')
const kind = ref<AccountKind>('current')
const original = ref({ name: '', kind: 'current' as AccountKind })
const resetName = ref(false)
const resetKind = ref(false)
const kinds = useAccountKinds(account)
const nameError = ref<string>()
const editFailure = ref<unknown>(null)
const deleteOpen = ref(false)

const logoOpen = ref(false)
const balanceOpen = ref(false)
// The currency the bank gives no balance for, while the dialog is about one.
const missing = ref<string>()

function startBalance(currency?: string) {
  missing.value = currency
  balanceOpen.value = true
}

const entryOpen = ref(false)
const entry = ref<Transaction | null>(null)
const removeOpen = ref(false)
const removeTarget = ref<Transaction | null>(null)

function startEntry(item: Transaction | null) {
  entry.value = item
  entryOpen.value = true
}

function askRemove(item: Transaction) {
  removeTarget.value = item
  removeOpen.value = true
}

const entryWarning = useTaxWarning(() =>
  removeOpen.value && removeTarget.value ? { transaction_id: removeTarget.value.id } : null,
)
const accountWarning = useTaxWarning(() => (deleteOpen.value ? { account_id: id.value } : null))
const documentWarning = useDocumentWarning(() => (deleteOpen.value ? { account_id: id.value } : null))
const marking = ref<TaxMarkTarget | null>(null)

async function removeEntry() {
  if (!removeTarget.value) return
  try {
    await removeTransaction.mutateAsync(removeTarget.value.id)
    notify.success(t('transactions.removed'))
  } catch (error) {
    notify.failure(error)
  }
}

function startEdit() {
  if (!account.value) return
  name.value = account.value.name
  kind.value = account.value.kind
  original.value = { name: name.value, kind: kind.value }
  resetName.value = false
  resetKind.value = false
  nameError.value = undefined
  editFailure.value = null
  editOpen.value = true
}

function useBankName() {
  if (!account.value?.bank_name) return
  name.value = account.value.bank_name
  resetName.value = true
  nameError.value = undefined
}

function useBankKind() {
  if (!account.value?.bank_kind) return
  kind.value = account.value.bank_kind
  resetKind.value = true
}

function chooseKind(value: string) {
  kind.value = value as AccountKind
  resetKind.value = false
}

async function edit() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  const changes: AccountInput = {}
  if (resetName.value) changes.reset_name = true
  else if (value !== original.value.name) changes.name = value
  if (resetKind.value) changes.reset_kind = true
  else if (kind.value !== original.value.kind) changes.kind = kind.value
  if (!Object.keys(changes).length) {
    editOpen.value = false
    return
  }
  editFailure.value = null
  try {
    await updateAccount.mutateAsync({ id: id.value, changes })
    editOpen.value = false
    notify.success(t('account.edit.saved'))
  } catch (error) {
    editFailure.value = error
  }
}

async function remove() {
  try {
    await deleteAccount.mutateAsync({ id: id.value, documentSet: documentWarning.documentSet.value })
    notify.success(t('account.delete.done'))
    await navigateTo(localePath('/accounts'))
  } catch (error) {
    notify.failure(error)
  }
}
const euro = 'EUR'
</script>

<template>
  <ViewFrame
    :title="title"
    :status="status"
    :error="query.error.value"
    :empty-title="t('account.notFound.title')"
    :empty-text="t('account.notFound.text')"
    @retry="query.refetch()"
  >
    <template #back>
      <p>
        <NuxtLink
          :to="localePath('/accounts')"
          class="inline-flex min-h-6 items-center gap-1.5 text-sm underline-offset-4 hover:underline max-md:min-h-11"
        >
          <ArrowLeft class="size-4" aria-hidden="true" />
          {{ t('account.back') }}
        </NuxtLink>
      </p>
    </template>
    <template #actions>
      <template v-if="account && manager">
        <UiButton v-if="canEnter" class="max-md:h-11" @click="startEntry(null)">
          {{ t('transactions.add') }}
        </UiButton>
        <UiButton v-if="canEnter" variant="outline" class="max-md:h-11" @click="startBalance()">
          {{ t('account.setBalance.action') }}
        </UiButton>
        <UiButton as-child variant="outline" class="max-md:h-11">
          <NuxtLink :to="localePath(`/import/${account.id}`)">{{ t('account.import') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" @click="startEdit">
          {{ t('account.edit.action') }}
        </UiButton>
        <UiButton
          v-if="!account.connected || account.picture_id"
          variant="outline"
          class="max-md:h-11"
          @click="logoOpen = true"
        >
          {{ t('account.logo.action') }}
        </UiButton>
      </template>
    </template>

    <div v-if="account" class="flex flex-col gap-6">
      <KindPrompt v-if="manager && account.kind_confirmation_needed" :key="account.id" :account="account" />
      <p v-if="account.valuation?.linked" class="text-sm text-muted-foreground">
        {{ t('account.linked') }}
      </p>
      <p v-else-if="manager && !account.connected && !canEnter" class="text-sm text-muted-foreground">
        {{ account.currency_defaulted ? t('account.defaultCurrency') : t('account.multipleCurrencies') }}
      </p>
      <div class="grid items-start gap-4 lg:grid-cols-2">
        <UiCard>
          <UiCardHeader class="flex items-center justify-between gap-4">
            <h2 class="leading-none font-semibold">{{ t('account.balance.title') }}</h2>
            <BankLogo :account="account" />
          </UiCardHeader>
          <UiCardContent class="flex flex-col gap-4">
            <template v-for="unit in account.balances" :key="unit.currency">
              <div v-if="unit.balance">
                <p class="text-2xl font-semibold tabular-nums">
                  {{
                    money(
                      unit.balance.amount_eur ?? unit.balance.amount,
                      unit.balance.amount_eur ? euro : unit.currency,
                    )
                  }}
                  <span
                    v-if="unit.balance.amount_eur && unit.currency !== euro"
                    class="block text-xs text-muted-foreground"
                    >{{ money(unit.balance.amount, unit.currency) }}</span
                  >
                </p>
                <p class="text-sm text-muted-foreground">
                  {{ t('accounts.asOf', { date: day(unit.balance.as_of) }) }}
                  <template v-if="unit.balance.source">
                    · {{ t(`balanceSource.${unit.balance.source}`) }}
                  </template>
                </p>
              </div>
              <p v-else class="text-muted-foreground">
                {{ t('accounts.noBalance', { currency: unit.currency }) }}
              </p>
              <p v-if="unit.state && unit.state !== 'supplied'" class="text-sm text-muted-foreground">
                {{ t(`balanceState.${unit.state}`, { currency: unit.currency }) }}
              </p>
              <UiButton
                v-if="manager && unit.entry_allowed"
                variant="outline"
                size="sm"
                class="self-start max-md:h-11"
                @click="startBalance(unit.currency)"
              >
                {{ t('account.setBalance.action') }}
                <span v-if="account.balances.length > 1">({{ unit.currency }})</span>
              </UiButton>
            </template>
            <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
              <dt class="text-muted-foreground">{{ t('account.details.kind') }}</dt>
              <dd>{{ t(`accountKind.${account.kind}`) }}</dd>
              <template v-if="account.iban">
                <dt class="text-muted-foreground">{{ t('account.details.iban') }}</dt>
                <dd class="break-all">{{ account.iban }}</dd>
              </template>
              <dt class="text-muted-foreground">{{ t('account.details.manager') }}</dt>
              <dd class="break-words">{{ account.managed_by.name || account.managed_by.email }}</dd>
              <template v-if="account.connection_state">
                <dt class="text-muted-foreground">{{ t('account.details.connection') }}</dt>
                <dd>{{ t(`connectionState.${account.connection_state}`) }}</dd>
              </template>
              <template v-if="account.synced_at">
                <dt class="text-muted-foreground">{{ t('account.details.synced') }}</dt>
                <dd>{{ dateTime(account.synced_at) }}</dd>
              </template>
            </dl>
            <ValuationDetails v-if="account.valuation?.source === 'depot'" :valuation="account.valuation" />
          </UiCardContent>
        </UiCard>
        <AccountHousehold :account="account" />
      </div>

      <AccountInterest
        v-if="account.kind === 'savings' || account.kind === 'fixed_term'"
        :account="account"
      />

      <UiAlert v-if="account.unreadable_entries" role="status">
        <UiAlertDescription>{{
          t('account.unreadableEntries', { product }, account.unreadable_entries)
        }}</UiAlertDescription>
      </UiAlert>

      <DepotPositions
        v-if="account.kind === 'depot' && account.valuation?.source === 'depot'"
        :account-id="account.id"
      />

      <PendingRows :items="pendingRows" :failed="!!pending.error.value" @retry="pending.refetch()" />

      <section aria-labelledby="account-transactions" class="flex flex-col gap-3">
        <div class="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id="account-transactions" class="font-semibold">{{ t('transactions.title') }}</h2>
          <NuxtLink
            :to="localePath({ path: '/transactions', query: { account_id: account.id } })"
            class="inline-block py-1 text-sm underline underline-offset-4"
          >
            {{ t('account.filter') }}
          </NuxtLink>
        </div>
        <div v-if="rowStatus === 'loading'" role="status" class="flex flex-col gap-3">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
        </div>
        <UiAlert v-if="transactions.error.value" variant="destructive" role="alert">
          <UiAlertDescription>
            <p>{{ t('transactions.failed') }}</p>
            <UiButton variant="outline" size="sm" class="mt-3" @click="transactions.refetch()">
              {{ t('states.error.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>
        <p v-if="rowStatus === 'empty' && pendingRows.length === 0" class="text-sm text-muted-foreground">
          {{ t('account.noTransactions') }}
        </p>
        <ExcludedBookings :count="transactions.data.value?.pages[0]?.excluded_bookings" />
        <TransactionRows
          v-if="rowStatus === 'content'"
          :items="rows"
          :label="t('transactions.booked')"
          :more="transactions.hasNextPage.value"
          :busy="transactions.asyncStatus.value === 'loading'"
          :editable="manager"
          taxable
          @tax="marking = taxTargetOf($event)"
          @more="transactions.loadNextPage()"
          @edit="startEntry"
          @remove="askRemove"
          @categorize="correcting = rows.find((row) => row.id === $event) ?? null"
          @project="grouping = rows.find((row) => row.id === $event) ?? null"
        />
      </section>
    </div>

    <template #dialogs>
      <template v-if="account && manager">
        <BalanceDialog v-model:open="balanceOpen" :account="account" :missing="missing" />
        <AccountLogoDialog v-model:open="logoOpen" :account="account" />
        <TransactionDialog v-model:open="entryOpen" :account-id="account.id" :transaction="entry" />
        <ConfirmDialog
          v-model:open="removeOpen"
          :title="
            t('transactions.confirmTitle', { date: removeTarget ? day(removeTarget.booking_date) : '' })
          "
          :description="
            t('transactions.confirmText', {
              amount: removeTarget ? signedMoney(removeTarget.amount, removeTarget.currency) : '',
              name: removeTarget ? titleOf(removeTarget) : '',
            })
          "
          :confirm-label="t('transactions.remove')"
          :note="entryWarning.note.value"
          :blocked="entryWarning.blocked.value"
          @confirm="removeEntry"
        />
      </template>
      <CategoryFlow v-model:transaction="correcting" />
      <ProjectFlow v-model:transaction="grouping" />
      <TaxMarkDialog v-model:target="marking" />
      <FormDialog
        v-if="manager && account"
        v-model:open="editOpen"
        :title="t('account.edit.action')"
        :description="t('account.edit.description')"
        :submit-label="t('form.save')"
        :busy="updateAccount.isLoading.value"
        :failure="editFailure"
        @submit="edit"
      >
        <TextField
          v-model="name"
          :hint="account.bank_name ? t('account.edit.bankName', { name: account.bank_name }) : undefined"
          :label="t('account.edit.field')"
          :error="nameError"
          :maxlength="100"
          required
          @update:model-value="resetName = false"
        />
        <UiButton
          v-if="account.bank_name && account.name_overridden"
          type="button"
          variant="outline"
          :disabled="resetName"
          @click="useBankName"
        >
          {{ t('account.edit.resetName') }}
        </UiButton>
        <SelectField
          :model-value="kind"
          :label="t('account.details.kind')"
          :options="kinds"
          :hint="account.iban ? t('account.edit.iban') : undefined"
          @update:model-value="chooseKind"
        />
        <p v-if="account.bank_kind" class="text-sm text-muted-foreground">
          {{ t('account.edit.bankKind', { kind: t(`accountKind.${account.bank_kind}`) }) }}
        </p>
        <UiButton
          v-if="account.bank_kind && account.kind_overridden"
          type="button"
          variant="outline"
          :disabled="resetKind"
          @click="useBankKind"
        >
          {{ t('account.edit.resetKind') }}
        </UiButton>
      </FormDialog>
      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('account.delete.confirmTitle', { name: title })"
        :description="t('account.delete.confirmText')"
        :confirm-label="t('account.delete.action')"
        :note="[accountWarning.note.value, documentWarning.note.value].filter(Boolean).join(' ')"
        :blocked="accountWarning.blocked.value || documentWarning.blocked.value"
        @confirm="remove"
      />
    </template>

    <template #empty-action>
      <UiButton as-child variant="outline">
        <NuxtLink :to="localePath('/accounts')">{{ t('account.back') }}</NuxtLink>
      </UiButton>
    </template>
    <template v-if="account && manager" #aside>
      <ImportList :account-id="account.id" />

      <section aria-labelledby="account-delete" class="flex flex-col gap-2">
        <h2 id="account-delete" class="font-semibold">{{ t('account.delete.title') }}</h2>
        <template v-if="account.connected || account.valuation?.linked">
          <p class="text-sm text-muted-foreground">
            {{ account.connected ? t('account.delete.connected') : t('account.delete.linked') }}
          </p>
          <p>
            <NuxtLink
              :to="localePath('/connections')"
              class="inline-block py-1 text-sm underline underline-offset-4"
            >
              {{ t('account.delete.toBankAccess') }}
            </NuxtLink>
          </p>
        </template>
        <template v-else>
          <p class="text-sm text-muted-foreground">{{ t('account.delete.text', { product }) }}</p>
          <div>
            <UiButton variant="destructive" class="max-md:h-11" @click="deleteOpen = true">
              {{ t('account.delete.action') }}
            </UiButton>
          </div>
        </template>
      </section>
    </template>
  </ViewFrame>
</template>
