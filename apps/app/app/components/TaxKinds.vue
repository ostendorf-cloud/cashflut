<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { TaxKind } from '@cashflut/api-client'

// The own kinds of the person, next to the fixed ones.
const { t } = useI18n()
const notify = useNotify()
const { addTaxKind, renameTaxKind, removeTaxKind } = useMutations()

const query = useTaxKindsQuery()
const items = computed(() => query.data.value?.items ?? [])
const status = computed(() => pickViewStatus(query.status.value, items.value.length))

const formOpen = ref(false)
const target = ref<TaxKind | null>(null)
const name = ref('')
const nameError = ref<string>()
const failure = ref<unknown>(null)

function edit(item: TaxKind | null) {
  target.value = item
  name.value = item?.name ?? ''
  nameError.value = undefined
  failure.value = null
  formOpen.value = true
}

async function store() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  failure.value = null
  try {
    if (target.value) await renameTaxKind.mutateAsync({ id: target.value.id, name: value })
    else await addTaxKind.mutateAsync(value)
    formOpen.value = false
    notify.success(t('tax.kinds.saved'))
  } catch (error) {
    failure.value = error
  }
}

const doomed = ref<TaxKind | null>(null)
const removeOpen = ref(false)
function ask(item: TaxKind) {
  doomed.value = item
  removeOpen.value = true
}
async function remove() {
  if (!doomed.value) return
  try {
    await removeTaxKind.mutateAsync(doomed.value.id)
    notify.success(t('tax.kinds.deleted'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section aria-labelledby="tax-kinds" class="flex max-w-2xl flex-col gap-3">
    <h2 id="tax-kinds" class="font-semibold">{{ t('tax.kinds.title') }}</h2>
    <p class="text-sm text-muted-foreground">{{ t('tax.kinds.text') }}</p>
    <div v-if="status === 'loading'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-12" />
    </div>
    <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('tax.kinds.failed') }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <p v-else-if="status === 'empty'" class="text-sm text-muted-foreground">{{ t('tax.kinds.empty') }}</p>
    <ul v-else class="divide-y overflow-hidden rounded-lg border bg-card">
      <li v-for="item in items" :key="item.id" class="flex flex-wrap items-center gap-2 p-3">
        <p class="min-w-0 flex-1 break-words">{{ item.name }}</p>
        <UiButton
          variant="outline"
          size="sm"
          class="max-md:h-11"
          :aria-label="t('tax.kinds.renameName', { name: item.name })"
          @click="edit(item)"
        >
          {{ t('tax.kinds.rename') }}
        </UiButton>
        <UiButton
          variant="outline"
          size="sm"
          class="max-md:h-11"
          :aria-label="t('tax.kinds.deleteName', { name: item.name })"
          @click="ask(item)"
        >
          {{ t('tax.kinds.delete') }}
        </UiButton>
      </li>
    </ul>
    <div>
      <UiButton variant="outline" class="max-md:h-11" @click="edit(null)">{{ t('tax.kinds.add') }}</UiButton>
    </div>
    <FormDialog
      v-model:open="formOpen"
      :title="target ? t('tax.kinds.renameTitle') : t('tax.kinds.add')"
      :description="t('tax.kinds.description')"
      :submit-label="target ? t('form.save') : t('tax.kinds.add')"
      :busy="addTaxKind.isLoading.value || renameTaxKind.isLoading.value"
      :failure="failure"
      @submit="store"
    >
      <TextField v-model="name" :label="t('tax.kinds.name')" :error="nameError" :maxlength="60" required />
    </FormDialog>
    <ConfirmDialog
      v-model:open="removeOpen"
      :title="t('tax.kinds.confirmTitle', { name: doomed?.name ?? '' })"
      :description="t('tax.kinds.confirmText')"
      :confirm-label="t('tax.kinds.delete')"
      @confirm="remove"
    />
  </section>
</template>
