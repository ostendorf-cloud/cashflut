<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account } from '@cashflut/api-client'

// Where an account belongs: the household with the shares, or the way into it.
const props = defineProps<{ account: Account }>()
const { t } = useI18n()
const { money, percent } = useFormat()
const localePath = useLocalePath()
const session = useSessionStore()
const notify = useNotify()
const { assignAccount } = useMutations()
const household = useHouseholdQuery()

const shared = computed(() => props.account.space.kind === 'household')
const manager = computed(() => props.account.managed_by.user_id === session.me?.id)
const members = computed(() => household.data.value?.members ?? [])

const accounts = useAccountsQuery()
const sharedAccounts = computed(
  () => accounts.data.value?.items.filter((a) => a.space.id === props.account.space.id) ?? [],
)
const sharesOpen = ref(false)
const assignOpen = ref(false)
const takeBackOpen = ref(false)

async function assign(householdId: string | null) {
  try {
    await assignAccount.mutateAsync({ id: props.account.id, assignment: { household_id: householdId } })
    notify.success(t(householdId ? 'account.household.added' : 'account.household.takenBack'))
  } catch (error) {
    notify.failure(error)
  }
}
const euro = 'EUR'
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('account.household.title') }}</h2>
      <UiCardDescription>
        {{
          shared
            ? t('account.household.shared', { name: account.space.name })
            : t('account.household.personal')
        }}
      </UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-4">
      <template v-if="shared">
        <dl class="grid grid-cols-[1fr_auto] gap-x-6 gap-y-2 text-sm tabular-nums">
          <template v-for="share in account.shares" :key="share.user_id">
            <dt class="min-w-0 break-words">
              {{ share.user_id === session.me?.id ? t('account.household.you') : share.name || share.email }}
            </dt>
            <dd class="text-right">{{ percent(share.percent) }}</dd>
          </template>
          <template v-for="p in household.data.value?.people" :key="p.id">
            <dt>{{ t('people.entry', { name: p.name }) }}</dt>
            <dd class="text-right">
              {{ percent(account.person_shares?.find((s) => s.person_id === p.id)?.percent ?? '0') }}
            </dd>
          </template>
          <dt class="text-muted-foreground">{{ t('account.household.unassigned') }}</dt>
          <dd class="text-right">{{ percent(account.unassigned_percent) }}</dd>
          <template v-for="entry in account.balances" :key="entry.currency">
            <template v-if="entry.my_balance !== null">
              <dt class="font-medium">{{ t('account.household.ownPart') }}</dt>
              <dd class="text-right font-medium">
                {{
                  money(
                    entry.my_balance_eur ?? entry.my_balance,
                    entry.my_balance_eur ? euro : entry.currency,
                  )
                }}
              </dd>
            </template></template
          >
        </dl>
        <div class="flex flex-wrap gap-2">
          <div v-if="accounts.isLoading.value || household.isLoading.value" role="status">
            <span class="sr-only">{{ t('states.loading') }}</span><UiSkeleton class="h-11 w-36" />
          </div>
          <div v-else-if="accounts.error.value || household.error.value" role="alert">
            <p>{{ t('states.error.title') }}</p>
            <UiButton
              variant="outline"
              @click="accounts.error.value ? accounts.refetch() : household.refetch()"
              >{{ t('states.error.retry') }}</UiButton
            >
          </div>
          <UiButton
            v-else-if="session.household"
            class="max-md:h-11"
            :disabled="members.length === 0 || !sharedAccounts.length"
            @click="sharesOpen = true"
          >
            {{ t('account.shares.action') }}
          </UiButton>
          <UiButton v-if="manager" variant="outline" class="max-md:h-11" @click="takeBackOpen = true">
            {{ t('account.household.takeBack') }}
          </UiButton>
        </div>
      </template>
      <template v-else-if="session.household">
        <div>
          <UiButton v-if="manager" class="max-md:h-11" @click="assignOpen = true">
            {{ t('account.household.add', { name: session.household.name }) }}
          </UiButton>
        </div>
      </template>
      <p v-else class="text-sm">
        <NuxtLink :to="localePath('/household')" class="inline-block py-1 underline underline-offset-4">
          {{ t('account.household.create') }}
        </NuxtLink>
      </p>

      <template v-if="session.household">
        <SharesDialog
          v-if="household.data.value && shared"
          v-model:open="sharesOpen"
          :account-id="account.id"
          :accounts="sharedAccounts"
          :household="household.data.value"
        />
        <ConfirmDialog
          v-model:open="assignOpen"
          :title="t('account.household.addTitle', { account: account.name, name: session.household.name })"
          :description="t('account.household.addText')"
          :confirm-label="t('account.household.addConfirm')"
          :destructive="false"
          @confirm="assign(session.household.id)"
        />
      </template>
      <ConfirmDialog
        v-model:open="takeBackOpen"
        :title="t('account.household.takeBackTitle', { account: account.name })"
        :description="t('account.household.takeBackText')"
        :confirm-label="t('account.household.takeBack')"
        @confirm="assign(null)"
      />
    </UiCardContent>
  </UiCard>
</template>
