<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
const props = defineProps<{ data: Schemas['MoneyOverview'] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const notify = useNotify()
const { saveOverview } = useMutations()
const accounts = useAccountsQuery()
const choices = ref(
  Object.fromEntries(props.data.settings.choices.map((c) => [c.account_id, c.included ? 'yes' : 'no'])),
)
const rows = computed(() =>
  props.data.defaults.map((d) => ({
    id: d.account_id,
    name: accounts.data.value?.items.find((a) => a.id === d.account_id)?.name,
    options: [
      { value: '', label: d.included ? t('overview.defaultYes') : t('overview.defaultNo') },
      { value: 'yes', label: t('overview.yes') },
      { value: 'no', label: t('overview.no') },
    ],
  })),
)
const failure = ref<unknown>()
async function save() {
  try {
    await saveOverview.mutateAsync({
      // The period has its own panel on the overview. Saving the accounts keeps it.
      ...props.data.settings,
      choices: Object.entries(choices.value)
        .filter(([, v]) => v)
        .map(([account_id, v]) => ({ account_id, included: v === 'yes' })),
    })
    open.value = false
    notify.success(t('overview.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>
<template>
  <FormDialog
    v-model:open="open"
    :title="t('overview.options')"
    :description="t('overview.defaults')"
    :submit-label="t('form.save')"
    :busy="saveOverview.isLoading.value || accounts.status.value !== 'success'"
    :failure="failure || accounts.error.value"
    @submit="save"
  >
    <template v-for="row in rows" :key="row.id">
      <SelectField
        v-if="row.name"
        :model-value="choices[row.id] ?? ''"
        :label="row.name"
        :options="row.options"
        @update:model-value="choices[row.id] = $event"
      />
    </template>
  </FormDialog>
</template>
