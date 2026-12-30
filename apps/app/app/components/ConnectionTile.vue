<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const props = defineProps<{
  title: string
  access: string
  address: string
  ids: string[]
  state: string
  last?: string | null
  expired: boolean
  active: boolean
  action?: string
}>()
defineEmits<{ renew: [] }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const all = useConnectedAccountsQuery()
const rows = computed(() => all.data.value?.items.filter((item) => props.ids.includes(item.id)) ?? [])
const count = computed(() =>
  t('links.count', { on: rows.value.filter((a) => a.enabled).length, total: rows.value.length }),
)
</script>
<template>
  <CustomDetailPanel
    :address="{ key: 'connection', value: address }"
    :title="title"
    :description="access"
    :close-label="t('dialog.close')"
  >
    <template #trigger>
      <CustomConnectionTile
        :title="title"
        :access="access"
        :state="state"
        :tone="expired ? 'destructive' : active ? 'success' : undefined"
        :accounts="
          all.data.value
            ? count + (rows.some((a) => a.counterpart_id) ? ' · ' + t('links.duplicate') : '')
            : undefined
        "
        :last-sync="last ? t('links.sync', { time: dateTime(last) }) : t('banks.connections.never')"
        :action="action"
        @action="$emit('renew')"
        ><template #mark><slot name="mark" /></template
      ></CustomConnectionTile>
    </template>
    <template #mark><slot name="mark" /></template>
    <slot />
    <UiButton v-if="all.error.value" @click="all.refetch()">{{ t('states.error.retry') }}</UiButton>
    <p v-else-if="!all.data.value" role="status">{{ t('states.loading') }}</p>
    <ConnectedAccounts v-else-if="rows.length" :rows="rows" />
  </CustomDetailPanel>
</template>
