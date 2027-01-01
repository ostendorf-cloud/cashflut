<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import type { DepotConnection } from '@cashflut/api-client'

const props = defineProps<{ connection: DepotConnection; now: number }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const notify = useNotify()
const { syncDepot, removeDepot } = useMutations()
const access = useDepotAccess()
const id = useId()
const router = useRouter()
const route = useRoute()

function renew(address: string) {
  if (portfolios.value.length > 1) {
    return router.push({ query: { ...route.query, connection: address } })
  }
  return access.start(props.connection.id)
}

const readable = computed(() => props.connection.state === 'active' || props.connection.state === 'paused')
const blockedUntil = computed(() => depotBlockedUntil(props.connection, props.now))
const portfolios = computed(() => {
  const groups = new Map<string, { title: string; ids: string[] }>()
  for (const link of props.connection.links) {
    const group = groups.get(link.portfolio_id) ?? {
      title: link.portfolio_name || 'Parqet',
      ids: [] as string[],
    }
    group.ids.push(link.account_id)
    groups.set(link.portfolio_id, group)
  }
  if (!groups.size) groups.set('', { title: 'Parqet', ids: [] })
  return Array.from(groups.values())
})
async function refresh() {
  try {
    await syncDepot.mutateAsync(props.connection.id)
    notify.success(t('depots.card.refreshStarted', { product }))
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
  <article v-for="group in portfolios" :key="group.ids[0] ?? connection.id" class="grid min-w-0">
    <ConnectionTile
      :title="group.title"
      access="Parqet"
      :ids="group.ids"
      :address="group.ids[0] ?? connection.id"
      :state="t(`depots.state.${connection.state}`)"
      :last="connection.last_success_at"
      :expired="connection.state === 'reconnect'"
      :active="connection.state === 'active'"
      :action="connection.state === 'reconnect' ? t('depots.card.renew') : undefined"
      @renew="renew(group.ids[0] ?? connection.id)"
    >
      <template #mark><CustomMark color-key="Parqet" initials="P" /></template>
      <p v-if="portfolios.length > 1">
        {{ t('links.scope', { names: portfolios.map((p) => p.title).join(', ') }) }}
      </p>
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

      <div class="flex flex-wrap gap-2">
        <UiButton
          v-if="readable"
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
      <ConfirmDialog
        v-model:open="removeOpen"
        :title="t('depots.card.removeTitle')"
        :description="t('depots.card.removeText', { product })"
        :confirm-label="t('depots.card.remove')"
        @confirm="remove"
      />
    </ConnectionTile>
  </article>
</template>
