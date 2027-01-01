<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'

// The three downloads. They go through the API client, so a refusal shows as a message and not as a
// page of the API.
const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const notify = useNotify()
const save = useSaveFile()

const downloads = [
  {
    path: '/v1/exports/accounts',
    file: 'accounts.csv',
    description: messageKey('settings.export.text'),
    label: messageKey('settings.export.accounts'),
  },
  {
    path: '/v1/exports/transactions',
    file: 'transactions.csv',
    description: messageKey('settings.export.transactionsText'),
    label: messageKey('settings.export.transactions'),
  },
  {
    path: '/v1/exports/data',
    file: 'data.json',
    description: messageKey('settings.export.dataText'),
    label: messageKey('settings.export.data'),
  },
] as const

const busy = ref(false)

const actions = computed(() =>
  downloads.map((item) => ({
    id: item.path,
    label: t(item.label),
    description: t(item.description),
    pending: busy.value,
  })),
)
async function download(id: string) {
  const item = downloads.find((entry) => entry.path === id)
  if (!item || busy.value) return
  busy.value = true
  try {
    save(
      body(
        await $api.GET(item.path, { params: { query: { reporting: 'EUR' } }, parseAs: 'blob' }),
      ) as unknown as Blob,
      item.file,
    )
  } catch (error) {
    notify.failure(error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <CustomSettingsExport :labels="settingsLabels[locale]" :actions="actions" @export="download" />
</template>
