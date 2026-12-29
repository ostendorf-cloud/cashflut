<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, Schemas } from '@cashflut/api-client'
import { endedTermWithoutNext, payoutKey, type InterestKind } from '~/utils/interest'

// Interest rate terms, yearly estimate before tax and rate suggestion for savings and fixed-term accounts.
const props = defineProps<{ account: Account }>()
const { t } = useI18n()
const { money, percent, day } = useFormat()
const session = useSessionStore()
const notify = useNotify()
const { deleteInterestTerm } = useMutations()

const kind = computed<InterestKind>(() => (props.account.kind === 'fixed_term' ? 'fixed_term' : 'savings'))
const singleCurrency = computed(() => props.account.balances.length === 1)
const currency = computed(() => props.account.balances[0]?.currency ?? 'EUR')
const manager = computed(() => props.account.managed_by.user_id === session.me?.id)

const query = useAccountInterestQuery(
  () => props.account.id,
  () => singleCurrency.value,
)
const data = computed(() => query.data.value)
const terms = computed(() => data.value?.terms ?? [])
const current = computed(() => data.value?.current ?? null)
const year = computed(() => data.value?.year ?? null)
const suggestion = computed(() => data.value?.suggestion ?? null)
const ended = computed(() => endedTermWithoutNext(kind.value, terms.value, today()))
const fromIsNotJan1 = computed(() => !!year.value && !year.value.from.endsWith('-01-01'))

const dialogOpen = ref(false)
const editing = ref<Schemas['InterestTerm'] | null>(null)
const initialSuggestion = ref<Schemas['InterestSuggestion'] | null>(null)
const removeOpen = ref(false)
const removeTarget = ref<Schemas['InterestTerm'] | null>(null)

function openAdd() {
  editing.value = null
  initialSuggestion.value = null
  dialogOpen.value = true
}

function openFromSuggestion() {
  if (!suggestion.value) return
  editing.value = null
  initialSuggestion.value = suggestion.value
  dialogOpen.value = true
}

function openEdit(term: Schemas['InterestTerm']) {
  editing.value = term
  initialSuggestion.value = null
  dialogOpen.value = true
}

function askRemove(term: Schemas['InterestTerm']) {
  removeTarget.value = term
  removeOpen.value = true
}

async function remove() {
  if (!removeTarget.value) return
  try {
    await deleteInterestTerm.mutateAsync({ accountId: props.account.id, termId: removeTarget.value.id })
    notify.success(t('interest.delete.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard v-if="singleCurrency">
    <UiCardHeader class="flex flex-row flex-wrap items-center justify-between gap-2">
      <div class="flex flex-col gap-1">
        <h2 class="leading-none font-semibold">{{ t('interest.title') }}</h2>
        <UiCardDescription>{{ t('interest.beforeTax') }}</UiCardDescription>
      </div>
      <UiButton v-if="manager && data" variant="outline" size="sm" class="max-md:h-11" @click="openAdd">
        {{ t('interest.add') }}
      </UiButton>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-4">
      <div v-if="!data && query.status.value !== 'error'" role="status">
        <span class="sr-only">{{ t('states.loading') }}</span>
        <UiSkeleton class="h-24" />
      </div>
      <UiAlert v-else-if="!data" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('interest.failed') }}</p>
          <UiButton variant="outline" size="sm" class="mt-3 max-md:h-11" @click="query.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <template v-else>
        <UiAlert v-if="manager && !current && suggestion" role="status">
          <UiAlertDescription class="flex flex-col gap-2">
            <p>{{ t('interest.suggestion.text', { rate: percent(suggestion.rate) }) }}</p>
            <p class="text-sm text-muted-foreground">{{ t('interest.suggestion.taxHint') }}</p>
            <div>
              <UiButton size="sm" class="max-md:h-11" @click="openFromSuggestion">
                {{ t('interest.suggestion.use') }}
              </UiButton>
            </div>
          </UiAlertDescription>
        </UiAlert>

        <UiAlert v-if="ended" role="status">
          <UiAlertDescription>
            {{
              kind === 'fixed_term'
                ? t('interest.ended.deposit', { date: day(ended.ends_on!) })
                : t('interest.ended.offer', { date: day(ended.ends_on!) })
            }}
          </UiAlertDescription>
        </UiAlert>

        <div v-if="current" class="flex flex-col gap-1">
          <p class="text-2xl font-semibold tabular-nums">{{ percent(current.rate) }}</p>
          <p class="text-sm text-muted-foreground">
            {{
              current.ends_on
                ? t('interest.current.range', {
                    from: day(current.valid_from),
                    to: day(current.ends_on),
                    payout: t(payoutKey(current.payout)),
                  })
                : t('interest.current.since', {
                    from: day(current.valid_from),
                    payout: t(payoutKey(current.payout)),
                  })
            }}
          </p>
          <p v-if="current.amount_limit" class="text-sm text-muted-foreground">
            {{
              t('interest.current.limit', {
                limit: money(current.amount_limit, currency),
                base: percent(current.base_rate ?? '0'),
              })
            }}
          </p>
        </div>
        <p v-else-if="terms.length === 0" class="text-sm text-muted-foreground">
          {{ t('interest.empty') }}
        </p>

        <div v-if="year" class="flex flex-col gap-2">
          <dl class="grid gap-3 sm:grid-cols-2">
            <div class="flex flex-col gap-1 rounded-lg border p-3">
              <dt class="text-sm text-muted-foreground">{{ t('interest.year.earned') }}</dt>
              <dd class="font-semibold tabular-nums">{{ money(year.earned, currency) }}</dd>
            </div>
            <div class="flex flex-col gap-1 rounded-lg border p-3">
              <dt class="text-sm text-muted-foreground">{{ t('interest.year.expected') }}</dt>
              <dd class="font-semibold tabular-nums">{{ money(year.expected, currency) }}</dd>
            </div>
          </dl>
          <p v-if="fromIsNotJan1" class="text-sm text-muted-foreground">
            {{ t('interest.year.from', { date: day(year.from) }) }}
          </p>
        </div>

        <div v-for="p in data?.payouts" :key="p.scope" class="rounded-lg border p-3">
          <h3 class="font-medium">
            {{ p.scope === 'personal' ? t('interestTax.personal') : t('interestTax.household') }}
          </h3>
          <p>{{ t('interestTax.period') }}</p>
          <p class="tabular-nums">
            {{
              t('interestTax.payout', {
                gross: money(p.gross, currency),
                tax: money(p.tax, currency),
                net: money(p.net, currency),
              })
            }}
          </p>
        </div>
        <div v-if="terms.length > 0" class="flex flex-col gap-2">
          <h3 class="text-sm font-medium">{{ t('interest.history') }}</h3>
          <ul class="divide-y rounded-lg border">
            <li
              v-for="item in terms"
              :key="item.id"
              class="flex flex-wrap items-center justify-between gap-2 p-3 text-sm"
            >
              <div class="flex min-w-0 flex-col gap-0.5">
                <p class="font-medium tabular-nums">
                  {{
                    t('interest.term.summary', {
                      rate: percent(item.rate),
                      payout: t(payoutKey(item.payout)),
                    })
                  }}
                </p>
                <p class="text-muted-foreground">
                  {{
                    item.ends_on
                      ? t('interest.term.range', { from: day(item.valid_from), to: day(item.ends_on) })
                      : t('interest.term.since', { from: day(item.valid_from) })
                  }}
                </p>
                <p v-if="item.amount_limit || item.base_rate" class="text-muted-foreground">
                  {{
                    item.amount_limit
                      ? t('interest.current.limit', {
                          limit: money(item.amount_limit, currency),
                          base: percent(item.base_rate ?? '0'),
                        })
                      : t('interest.term.afterOffer', { base: percent(item.base_rate ?? '0') })
                  }}
                </p>
              </div>
              <div v-if="manager" class="flex flex-wrap gap-2">
                <UiButton variant="outline" size="sm" class="max-md:h-11" @click="openEdit(item)">
                  {{ t('interest.edit') }}
                  <span class="sr-only">{{ day(item.valid_from) }}</span>
                </UiButton>
                <UiButton variant="outline" size="sm" class="max-md:h-11" @click="askRemove(item)">
                  {{ t('interest.delete.action') }}
                  <span class="sr-only">{{ day(item.valid_from) }}</span>
                </UiButton>
              </div>
            </li>
          </ul>
        </div>
      </template>

      <InterestDialog
        v-if="manager"
        v-model:open="dialogOpen"
        :account-id="account.id"
        :kind="kind"
        :currency="currency"
        :term="editing"
        :initial-suggestion="initialSuggestion"
        :dialog-suggestion="current ? suggestion : null"
      />
      <ConfirmDialog
        v-if="manager"
        v-model:open="removeOpen"
        :title="t('interest.delete.title')"
        :description="t('interest.delete.text')"
        :confirm-label="t('interest.delete.confirm')"
        @confirm="remove"
      />
    </UiCardContent>
  </UiCard>
</template>
