<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { CircleCheck, CircleDashed, CirclePause, CircleX } from '@lucide/vue'
import type { DepotConnection, DepotLink } from '@cashflut/api-client'

// One connection to Parqet: its state, the accounts that take their value from it and what can be
// done with it. The client ID tells several
// connections apart.
const props = defineProps<{ connection: DepotConnection; now: number }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const localePath = useLocalePath()
const notify = useNotify()
const { syncDepot, unlinkDepot, removeDepot } = useMutations()
const access = useDepotAccess()
const id = useId()

const icons = { pending: CircleDashed, active: CircleCheck, paused: CirclePause, reconnect: CircleX }
const readable = computed(() => props.connection.state === 'active' || props.connection.state === 'paused')
const blockedUntil = computed(() => depotBlockedUntil(props.connection, props.now))
// The first thing to do with a new connection is to choose the accounts.
const choosing = ref(props.connection.state === 'active' && props.connection.links.length === 0)

async function refresh() {
  try {
    await syncDepot.mutateAsync(props.connection.id)
    notify.success(t('depots.card.refreshStarted', { product }))
  } catch (error) {
    notify.failure(error)
  }
}

const unlinkOpen = ref(false)
const unlinking = ref<DepotLink | null>(null)
function askUnlink(link: DepotLink) {
  unlinking.value = link
  unlinkOpen.value = true
}
async function unlink() {
  const link = unlinking.value
  if (!link) return
  try {
    await unlinkDepot.mutateAsync({ id: props.connection.id, accountId: link.account_id })
    notify.success(t('depots.unlink.done', { name: link.account_name }))
  } catch (error) {
    notify.failure(error)
  }
}

const removeOpen = ref(false)
async function remove() {
  try {
    await removeDepot.mutateAsync(props.connection.id)
    notify.success(t('depots.card.removed'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <li class="flex min-w-0 flex-col gap-3 p-4" :aria-labelledby="`${id}-name`">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 :id="`${id}-name`" class="min-w-0 font-medium break-all">
        {{ t('depots.card.name', { id: connection.client_id }) }}
      </h3>
      <p
        class="flex items-center gap-1.5 text-sm font-medium"
        :class="{ 'text-destructive': connection.state === 'reconnect' }"
      >
        <component :is="icons[connection.state]" class="size-4" aria-hidden="true" />
        {{ t(`depots.state.${connection.state}`) }}
      </p>
    </div>
    <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
      <dt class="text-muted-foreground">{{ t('depots.card.lastRead') }}</dt>
      <dd>
        <template v-if="connection.reading">{{ t('depots.card.reading') }}</template>
        <template v-else>
          {{
            connection.last_success_at ? dateTime(connection.last_success_at) : t('depots.card.never')
          }}</template
        >
      </dd>
      <template v-if="connection.error_code">
        <dt class="text-muted-foreground">{{ t('depots.card.problem') }}</dt>
        <dd class="text-destructive">{{ t(depotErrorKey(connection.error_code), { product }) }}</dd>
      </template>
      <template v-if="connection.next_read_at && !connection.reading">
        <dt class="text-muted-foreground">{{ t('depots.card.nextRead') }}</dt>
        <dd>
          {{
            Date.parse(connection.next_read_at) > now
              ? dateTime(connection.next_read_at)
              : t('depots.card.soon')
          }}
        </dd>
      </template>
    </dl>

    <div v-if="connection.state !== 'pending' || connection.links.length > 0" class="flex flex-col gap-2">
      <h4 :id="`${id}-links`" class="text-sm font-medium">{{ t('depots.card.links') }}</h4>
      <p v-if="connection.links.length === 0" class="text-sm text-muted-foreground">
        {{ t('depots.card.noLinks') }}
      </p>
      <ul v-else class="divide-y rounded-md border" :aria-labelledby="`${id}-links`">
        <li
          v-for="link in connection.links"
          :key="link.account_id"
          class="flex flex-wrap items-center justify-between gap-2 p-3 text-sm"
        >
          <div class="flex min-w-0 flex-col gap-1">
            <NuxtLink
              :to="localePath(`/accounts/${link.account_id}`)"
              class="inline-block min-h-6 break-words underline underline-offset-4"
              >{{ link.account_name }}</NuxtLink
            >
            <span class="text-muted-foreground">{{ t(`depots.kind.${link.kind}`) }}</span>
            <span v-if="link.failed" class="text-destructive">{{ t('depots.card.incomplete') }}</span>
          </div>
          <UiButton
            variant="outline"
            size="sm"
            class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
            @click="askUnlink(link)"
          >
            {{ t('depots.unlink.action') }}
            <span class="sr-only">{{ link.account_name }}</span>
          </UiButton>
        </li>
      </ul>
    </div>

    <div class="flex flex-wrap gap-2">
      <UiButton
        v-if="readable"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        :variant="choosing ? 'outline' : 'default'"
        :aria-expanded="choosing"
        @click="choosing = !choosing"
      >
        {{ choosing ? t('depots.card.hide') : t('depots.card.choose') }}
        <span class="sr-only">{{ connection.client_id }}</span>
      </UiButton>
      <UiButton
        v-if="readable && connection.links.length > 0"
        variant="outline"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        :disabled="!!blockedUntil || connection.reading || syncDepot.isLoading.value"
        :aria-describedby="blockedUntil ? `${id}-limit` : undefined"
        @click="refresh"
      >
        {{ t('depots.card.refresh') }}
        <span class="sr-only">{{ connection.client_id }}</span>
      </UiButton>
      <UiButton
        :variant="readable ? 'outline' : 'default'"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        :disabled="access.busy.value"
        @click="access.start(connection.id)"
      >
        {{ connection.state === 'pending' ? t('depots.card.allow') : t('depots.card.renew') }}
        <span class="sr-only">{{ connection.client_id }}</span>
      </UiButton>
      <UiButton
        variant="outline"
        class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        @click="removeOpen = true"
      >
        {{ t('depots.card.remove') }}
        <span class="sr-only">{{ t('depots.card.name', { id: connection.client_id }) }}</span>
      </UiButton>
    </div>
    <p v-if="blockedUntil" :id="`${id}-limit`" role="status" class="text-sm text-muted-foreground">
      {{ t('depots.card.limit', { time: dateTime(blockedUntil) }) }}
    </p>
    <p v-if="readable" class="text-sm text-muted-foreground">{{ t('depots.card.broker', { product }) }}</p>
    <DepotMapping v-if="readable && choosing" :connection="connection" />

    <ConfirmDialog
      v-model:open="unlinkOpen"
      :title="t('depots.unlink.title', { name: unlinking?.account_name ?? '' })"
      :description="t('depots.unlink.text')"
      :confirm-label="t('depots.unlink.action')"
      @confirm="unlink"
    />
    <ConfirmDialog
      v-model:open="removeOpen"
      :title="t('depots.card.removeTitle')"
      :description="t('depots.card.removeText', { product })"
      :confirm-label="t('depots.card.remove')"
      @confirm="remove"
    />
  </li>
</template>
