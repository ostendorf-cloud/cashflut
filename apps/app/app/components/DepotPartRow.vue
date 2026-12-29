<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, DepotConnection, DepotPart } from '@cashflut/api-client'

// One part of a portfolio, and the account that takes its value. `accounts` are those that can.
const props = defineProps<{
  connection: DepotConnection
  portfolioId: string
  part: DepotPart
  accounts: Account[]
}>()
const { t } = useI18n()
const { money } = useFormat()
const localePath = useLocalePath()
const notify = useNotify()
const textOf = useErrorText()
const { linkDepot } = useMutations()

const title = computed(() => {
  if (props.part.type === 'securities') return t('depots.kind.securities')
  return props.part.name || props.part.sub_account || t('depots.map.cash')
})
const link = computed(() => linkOf(props.connection, props.portfolioId, props.part.id))
const included = ref(!props.part.excluded_by_default)
const chosen = ref('')
const choiceError = ref<string>()
const failure = ref<unknown>(null)
const options = computed(() => [
  { value: '', label: t('depots.map.choose') },
  ...props.accounts.map((account) => ({ value: account.id, label: account.name })),
])

async function save() {
  const account = props.accounts.find((item) => item.id === chosen.value)
  const kind = account && partKindFor(props.part, account.kind)
  choiceError.value = kind ? undefined : messageKey('depots.map.missing')
  if (!account || !kind) return
  failure.value = null
  try {
    await linkDepot.mutateAsync({
      id: props.connection.id,
      accountId: account.id,
      link: { portfolio_id: props.portfolioId, part_id: props.part.id, kind },
    })
    chosen.value = ''
    notify.success(t('depots.map.done', { name: account.name }))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <li class="flex min-w-0 flex-col gap-3 p-3 text-sm">
    <div class="flex flex-wrap items-start justify-between gap-2">
      <div class="flex min-w-0 flex-col gap-1">
        <p class="font-medium break-words">{{ title }}</p>
        <p v-if="part.type === 'securities'" class="text-muted-foreground">
          {{ t('depots.map.positions', part.positions) }}
        </p>
        <p v-else-if="part.name && part.sub_account" class="break-words text-muted-foreground">
          {{ part.sub_account }}
        </p>
      </div>
      <p v-if="part.amount !== null" class="font-medium tabular-nums">
        {{ money(part.amount, part.currency) }}
      </p>
      <p v-else class="text-muted-foreground">{{ t('depots.map.noValue') }}</p>
    </div>
    <p v-if="link">{{ t('depots.map.linked', { name: link.account_name }) }}</p>
    <p v-else-if="part.amount === null" class="text-muted-foreground">{{ t('depots.map.noValueText') }}</p>
    <div v-else-if="!included" class="flex flex-col items-start gap-2">
      <p class="text-muted-foreground">{{ t('depots.map.excluded') }}</p>
      <UiButton
        variant="outline"
        size="sm"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        @click="included = true"
      >
        {{ t('depots.map.include') }}
      </UiButton>
    </div>
    <p v-else-if="accounts.length === 0" class="text-muted-foreground">
      {{
        part.type === 'securities'
          ? t('depots.map.noDepot', { currency: part.currency })
          : t('depots.map.noCash', { currency: part.currency })
      }}
      <NuxtLink
        :to="localePath('/accounts')"
        class="inline-block py-1 text-foreground underline underline-offset-4"
        >{{ t('depots.map.toAccounts') }}</NuxtLink
      >
    </p>
    <form v-else novalidate class="flex flex-col items-start gap-3" @submit.prevent="save">
      <UiAlert v-if="failure" variant="destructive" role="alert">
        <UiAlertDescription>{{ textOf(failure) }}</UiAlertDescription>
      </UiAlert>
      <SelectField
        v-model="chosen"
        :label="t('depots.map.account', { part: title })"
        :options="options"
        :error="choiceError"
      />
      <UiButton
        type="submit"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        :disabled="linkDepot.isLoading.value"
      >
        {{ t('depots.map.link') }}
        <span class="sr-only">{{ title }}</span>
      </UiButton>
    </form>
  </li>
</template>
