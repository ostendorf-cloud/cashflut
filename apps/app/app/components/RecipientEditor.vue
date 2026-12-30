<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas, Transaction } from '@cashflut/api-client'
const props = defineProps<{ booking: Transaction; group?: string }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const groups = useRecipientGroups()
const notify = useNotify()
const { changeRecipient } = useMutations()
const id = ref(props.group ?? '')
const selected = computed(() => groups.data.value?.items.find((g) => g.id === id.value))
const options = computed(() => [
  { value: '', label: t('recipient.new') },
  ...(groups.data.value?.items ?? []).map((g) => ({ value: g.id, label: g.name })),
])
const name = ref('')
const booking = ref<Transaction | null>(props.booking)
const add = ref<(Schemas['RecipientSeed'] & { label: string })[]>([])
const remove = ref<string[]>([])
const confirming = ref(false)
watch(
  [id, () => groups.status.value],
  () => {
    if (groups.status.value !== 'success') return
    name.value = selected.value?.name ?? ''
    add.value = []
    remove.value = []
  },
  { immediate: true },
)
function include(kind: 'name' | 'iban') {
  const row = booking.value
  if (!row) return
  const label = kind === 'name' ? row.counterparty_name : row.counterparty_iban
  if (add.value.some((a) => a.kind === kind && a.label === label)) return
  add.value.push({ transaction_id: row.id, kind, label })
}
async function save(ungroup = false) {
  try {
    await changeRecipient.mutateAsync({
      id: id.value || undefined,
      input: ungroup
        ? undefined
        : {
            name: name.value,
            remove: remove.value,
            add: add.value.map(({ kind, transaction_id }) => ({ kind, transaction_id })),
          },
    })
    notify.success(t('recipient.updated'))
    emit('close')
  } catch (e) {
    notify.failure(e)
  }
}
</script>
<template>
  <section class="grid min-w-0 gap-4 rounded-lg border p-4">
    <h2 class="font-semibold">{{ t('recipient.edit') }}</h2>
    <p>{{ t('recipient.privacy') }}</p>
    <p v-if="groups.status.value === 'pending'" role="status">{{ t('states.loading') }}</p>
    <div v-else-if="groups.error.value" role="alert">
      {{ t('recipient.failed') }} <UiButton @click="groups.refetch()">{{ t('states.error.retry') }}</UiButton>
    </div>
    <template v-else>
      <SelectField v-model="id" :label="t('recipient.group')" :options="options" />
      <TextField v-model="name" :label="t('recipient.name')" :maxlength="100" required />
      <ul v-if="selected?.aliases.length" class="divide-y">
        <li
          v-for="a in selected.aliases"
          :key="a.id"
          class="flex flex-wrap items-center justify-between gap-2 py-2"
        >
          <span class="min-w-0 wrap-anywhere" :class="{ 'line-through': remove.includes(a.id) }">{{
            a.value
          }}</span>
          <UiButton
            v-if="remove.includes(a.id)"
            variant="ghost"
            @click="remove = remove.filter((key) => key !== a.id)"
            >{{ t('recipient.keep') }}</UiButton
          >
          <UiButton v-else variant="outline" @click="remove.push(a.id)">{{ t('recipient.unjoin') }}</UiButton>
        </li>
      </ul>
      <BookingSelect v-model="booking" />
      <div v-if="booking" class="flex flex-wrap gap-2">
        <UiButton v-if="booking.counterparty_name" variant="outline" @click="include('name')">{{
          t('recipient.addName')
        }}</UiButton>
        <UiButton v-if="booking.counterparty_iban" variant="outline" @click="include('iban')">{{
          t('recipient.addIban')
        }}</UiButton>
      </div>
      <ul aria-live="polite">
        <li
          v-for="(a, i) in add"
          :key="a.transaction_id + a.kind"
          class="flex flex-wrap items-center justify-between gap-2"
        >
          <span class="min-w-0 wrap-anywhere">{{ a.label }}</span>
          <UiButton variant="ghost" @click="add.splice(i, 1)">{{ t('recipient.unjoin') }}</UiButton>
        </li>
      </ul>
      <p v-if="!id && !add.length">{{ t('recipient.pick') }}</p>
      <div class="flex flex-wrap gap-2">
        <UiButton
          :disabled="!name.trim() || (!id && !add.length) || changeRecipient.isLoading.value"
          @click="save()"
          >{{ t('form.save') }}</UiButton
        >
        <UiButton v-if="selected" variant="outline" @click="confirming = true">{{
          t('recipient.delete')
        }}</UiButton>
      </div>
      <ConfirmDialog
        v-model:open="confirming"
        :title="t('recipient.delete')"
        :description="t('recipient.confirm', { name })"
        :confirm-label="t('recipient.delete')"
        @confirm="save(true)"
      />
    </template>
  </section>
</template>
