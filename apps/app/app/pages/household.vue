<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from '#ui/components/ui/dropdown-menu'
import { ChevronRight, ChevronDown, Plus } from '@lucide/vue'
import { product } from '../../shared/product'

import type { Invitation } from '@cashflut/api-client'

const { t } = useI18n()
const session = useSessionStore()
const notify = useNotify()
const { dateTime } = useFormat()
const { createHousehold, renameHousehold, leaveHousehold, invite, withdrawInvitation } = useMutations()
useHead({ title: () => t('household.title') })

const household = useHouseholdQuery()
const accounts = useAccountsQuery()
const localePath = useLocalePath()
const shared = computed(
  () => accounts.data.value?.items.filter((a) => a.space.id === data.value?.id && a.enabled !== false) ?? [],
)
const invitations = useInvitationsQuery()
const received = useReceivedInvitationsQuery()

const data = computed(() => (session.household ? household.data.value : undefined))
const status = computed<ViewStatus>(() => {
  if (!session.household) return 'empty'
  return pickViewStatus(household.status.value, data.value ? 1 : 0)
})
const invitationRows = computed(() => invitations.data.value?.items ?? [])
const invitationStatus = computed(() => pickViewStatus(invitations.status.value, invitationRows.value.length))

// One dialog creates and renames.
const nameOpen = ref(false)
const name = ref('')
const nameError = ref<string>()
const nameFailure = ref<unknown>(null)

function openName() {
  name.value = session.household?.name ?? ''
  nameError.value = undefined
  nameFailure.value = null
  nameOpen.value = true
}

async function saveName() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  nameFailure.value = null
  const id = session.household?.id
  try {
    if (id) await renameHousehold.mutateAsync({ id, name: value })
    else await createHousehold.mutateAsync(value)
    nameOpen.value = false
    notify.success(t(id ? 'household.rename.saved' : 'household.create.saved'))
  } catch (error) {
    nameFailure.value = error
  }
}

const claim = ref('')
const email = ref('')
const emailError = ref<string>()
const sent = ref('')

async function sendInvitation() {
  const value = email.value.trim()
  sent.value = ''
  emailError.value = /^[^\s@]+@[^\s@]+$/.test(value) ? undefined : messageKey('household.invite.invalid')
  if (emailError.value || !session.household) return
  try {
    await invite.mutateAsync({ id: session.household.id, email: value, person_id: claim.value || undefined })
    claim.value = ''
    sent.value = value
    email.value = ''
  } catch (error) {
    notify.failure(error)
  }
}

const withdrawOpen = ref(false)
const withdrawing = ref<Invitation | null>(null)
function askWithdraw(invitation: Invitation) {
  withdrawing.value = invitation
  withdrawOpen.value = true
}
async function withdraw() {
  if (!session.household || !withdrawing.value) return
  try {
    await withdrawInvitation.mutateAsync({
      id: session.household.id,
      invitationId: withdrawing.value.id,
    })
    notify.success(t('household.invitations.withdrawn'))
  } catch (error) {
    notify.failure(error)
  }
}

const historyOpen = ref(false)
const entries = useTemplateRef('entries')
const leaveOpen = ref(false)
const last = computed(() => data.value?.members.length === 1)
async function leave() {
  if (!session.household) return
  try {
    await leaveHousehold.mutateAsync(session.household.id)
    notify.success(t('household.leave.done'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    report-actions
    :title="data?.name ?? t('household.title')"
    :description="
      data
        ? t('reports.members', data.members.length + (data.people?.length ?? 0))
        : t('household.description')
    "
    :status="status"
    :error="session.household ? household.error.value : null"
    :empty-title="t('household.empty.title')"
    :empty-text="t('household.empty.text')"
    @retry="household.refetch()"
  >
    <template v-if="data" #actions
      ><DropdownMenu>
        <DropdownMenuTrigger as-child
          ><UiButton variant="outline">{{ t('reports.more') }}<ChevronDown /></UiButton
        ></DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          <DropdownMenuItem @select="openName">{{ t('household.rename.action') }}</DropdownMenuItem>
          <DropdownMenuItem @select="entries?.start()">{{ t('people.add') }}</DropdownMenuItem>
          <DropdownMenuItem @select="historyOpen = true">{{
            t('household.invitations.title')
          }}</DropdownMenuItem>
          <DropdownMenuItem @select="leaveOpen = true">{{ t('household.leave.action') }}</DropdownMenuItem>
        </DropdownMenuContent></DropdownMenu
      >
      <CustomDetailPanel
        v-model:open="historyOpen"
        :title="t('household.invitations.title')"
        :close-label="t('dialog.close')"
      >
        <p v-if="!invitationRows.some((row) => row.state !== 'open')">
          {{ t('household.invitations.empty') }}
        </p>
        <p v-for="row in invitationRows.filter((row) => row.state !== 'open')" :key="row.id">
          {{ row.email }} · {{ t(`invitationState.${row.state}`) }}
        </p>
      </CustomDetailPanel>
      <CustomDetailPanel
        :title="t('household.invite.title')"
        :description="t('household.invite.text', { product })"
        :close-label="t('dialog.close')"
        ><template #trigger
          ><UiButton class="max-md:h-11">{{ t('reports.invite') }}</UiButton></template
        >
        <form novalidate class="flex flex-col items-start gap-3" @submit.prevent="sendInvitation">
          <SelectField
            v-if="data.people?.length"
            v-model="claim"
            :label="t('people.claim')"
            :options="[
              { value: '', label: t('people.newMember') },
              ...data.people.map((p) => ({ value: p.id, label: p.name })),
            ]"
          />
          <TextField
            v-model="email"
            type="email"
            inputmode="email"
            :label="t('household.invite.field')"
            :error="emailError"
            :maxlength="254"
            required
          />
          <UiButton type="submit" class="max-md:h-11" :disabled="invite.isLoading.value">
            {{ t('household.invite.action') }}
          </UiButton>
        </form>
        <p role="status" class="text-sm break-words">
          {{ sent ? t('household.invite.sent', { email: sent }) : '' }}
        </p>
      </CustomDetailPanel></template
    ><template #banner>
      <UiAlert v-if="received.error.value" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('household.received.failed') }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="received.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <ReceivedInvitations :items="received.data.value?.items ?? []" />
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="openName">{{ t('household.create.action') }}</UiButton>
    </template>

    <div v-if="data" class="grid grid-cols-1 items-start gap-6">
      <UiSkeleton v-if="invitationStatus === 'loading'" class="h-16" />
      <UiAlert v-if="invitations.error.value" variant="destructive" role="alert">
        <UiAlertDescription>
          <p>{{ t('household.invitations.failed') }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="invitations.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
      <ul class="grid gap-3 md:grid-cols-2 xl:grid-cols-3" :aria-label="t('household.members.label')">
        <li v-for="member in data.members" :key="member.user_id">
          <CustomDetailPanel :title="member.name || member.email" :close-label="t('dialog.close')">
            <template #trigger
              ><button
                type="button"
                class="flex h-full w-full items-center gap-3 rounded-xl border bg-card p-4 text-left hover:bg-muted"
              >
                <CustomMark
                  class="rounded-full!"
                  :color-key="member.user_id"
                  :initials="(member.name || member.email).slice(0, 1)"
                />
                <span class="min-w-0 flex-1 wrap-anywhere"
                  >{{ member.name || member.email }}
                  {{ member.user_id === session.me?.id ? t('household.members.you') : '' }}
                  <span v-if="member.name && member.email" class="block text-sm text-muted-foreground">{{
                    member.email
                  }}</span></span
                ><ChevronRight class="size-4" /></button
            ></template>
            <template #mark
              ><CustomMark
                class="rounded-full!"
                :color-key="member.user_id"
                :initials="(member.name || member.email).slice(0, 1)"
            /></template>
            <p v-if="member.name && member.email" class="break-all">{{ member.email }}</p>
          </CustomDetailPanel>
        </li>
        <li v-for="person in data.people" :key="person.id">
          <button
            type="button"
            class="flex h-full w-full items-center gap-3 rounded-xl border bg-card p-4 text-left hover:bg-muted"
            @click="entries?.start(person)"
          >
            <img
              v-if="person.picture_id"
              class="size-10 rounded-full object-cover"
              alt=""
              :src="'/v1/household-person-pictures/' + person.picture_id + '/content'"
            />
            <CustomMark
              v-else
              class="rounded-full!"
              :color-key="person.id"
              :initials="person.name.slice(0, 1)"
            />
            <span class="min-w-0 flex-1 wrap-anywhere"
              >{{ person.name
              }}<span class="block text-sm text-muted-foreground">{{ t('people.offline') }}</span></span
            ><ChevronRight class="size-4" />
          </button>
        </li>
        <li
          v-for="item in invitationRows.filter((row) => row.state === 'open')"
          :key="item.id"
          class="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4"
        >
          <CustomMark class="rounded-full!" :color-key="item.id" :initials="item.email.slice(0, 1)" />
          <div class="min-w-0 flex-auto basis-48">
            <p class="text-sm font-semibold wrap-anywhere">{{ item.email }}</p>
            <p class="text-sm text-muted-foreground">
              {{ t(`invitationState.${item.state}`) }}
              <template v-if="item.state === 'open'">
                · {{ t('household.invitations.until', { time: dateTime(item.expires_at) }) }}
              </template>
            </p>
          </div>
          <UiButton
            v-if="item.state === 'open'"
            variant="outline"
            size="sm"
            class="max-md:h-11 max-md:w-full"
            @click="askWithdraw(item)"
          >
            {{ t('household.invitations.withdraw') }}
            <span class="sr-only">{{ item.email }}</span>
          </UiButton>
        </li>
      </ul>
      <div class="grid gap-4 xl:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <HouseholdEntries ref="entries" :key="data.id" :household="data" />
        <section class="flex min-w-0 flex-col gap-3 rounded-xl border bg-card p-5">
          <h2 class="font-semibold">{{ t('reports.shared') }}</h2>
          <UiSkeleton v-if="accounts.isLoading.value" class="h-20" /><UiButton
            v-else-if="accounts.error.value"
            @click="accounts.refetch()"
            >{{ t('states.error.retry') }}</UiButton
          >
          <ul v-else-if="shared.length" class="divide-y">
            <AccountRow
              v-for="a in shared"
              :key="a.id"
              compact
              :account="a"
              :manager="a.managed_by.name || a.managed_by.email"
              :to="localePath('/accounts/' + a.id)"
            />
          </ul>
          <UiButton as-child variant="ghost" class="self-start ml-13 px-0!"
            ><NuxtLink :to="localePath('/accounts')"><Plus />{{ t('reports.share') }}</NuxtLink></UiButton
          >
        </section>
      </div>
      <HouseholdCounting :accounts="shared" />
    </div>

    <template #dialogs>
      <FormDialog
        v-model:open="nameOpen"
        :title="session.household ? t('household.rename.action') : t('household.create.action')"
        :description="t('household.create.description')"
        :submit-label="session.household ? t('form.save') : t('household.create.action')"
        :busy="createHousehold.isLoading.value || renameHousehold.isLoading.value"
        :failure="nameFailure"
        @submit="saveName"
      >
        <TextField
          v-model="name"
          :label="t('household.create.field')"
          :error="nameError"
          :maxlength="100"
          required
        />
      </FormDialog>
      <ConfirmDialog
        v-model:open="withdrawOpen"
        :title="t('household.invitations.confirmTitle', { email: withdrawing?.email ?? '' })"
        :description="t('household.invitations.confirmText')"
        :confirm-label="t('household.invitations.withdraw')"
        @confirm="withdraw"
      />
      <ConfirmDialog
        v-model:open="leaveOpen"
        :title="t('household.leave.confirmTitle', { name: data?.name ?? '' })"
        :description="
          t('household.leave.text') +
          ' ' +
          t('people.privacy') +
          ' ' +
          (last ? t('household.leave.confirmLast') : t('household.leave.confirmText'))
        "
        :confirm-label="t('household.leave.action')"
        @confirm="leave"
      />
    </template>
  </ViewFrame>
</template>
