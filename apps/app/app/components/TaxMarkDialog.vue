<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Download, Trash2 } from '@lucide/vue'
import { taxKindKeys, type TaxKindKey, type TaxReceipt } from '@cashflut/api-client'

// The tax mark of one transaction: its kind, year and note, and once it exists its receipts. The
// page keeps it outside its list, because a marked row may be read again while the dialog is open.
const target = defineModel<TaxMarkTarget | null>('target', { required: true })
const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const notify = useNotify()
const { day, signedMoney } = useFormat()
const save = useSaveFile()
const { addTaxMark, changeTaxMark, removeTaxMark, addReceipt, removeReceipt } = useMutations()

const open = ref(false)
const markId = ref<string | null>(null)
const kind = ref('')
const year = ref('')
const note = ref('')
const errors = ref<{ kind?: string; year?: string; file?: string }>({})
const failure = ref<unknown>(null)
const fileKey = ref(0)
// The form takes the stored values once, so that a later read does not undo what the person types.
const filled = ref(false)

const query = useTaxMarkQuery(() => (open.value ? markId.value : null))
const mark = computed(() => (markId.value && query.data.value?.id === markId.value ? query.data.value : null))
const receipts = computed(() => mark.value?.receipts ?? [])
const kinds = useTaxKindsQuery(() => open.value)
const storage = useFileStorageQuery(() => open.value)
const storageState = computed(() => storage.data.value?.state)

watch(target, (value) => {
  if (!value) return
  markId.value = value.markId
  kind.value = ''
  year.value = ''
  note.value = ''
  filled.value = value.markId === null
  errors.value = {}
  failure.value = null
  open.value = true
})
watch(open, (value) => {
  if (!value) target.value = null
})
watch(
  mark,
  (value) => {
    if (!value || filled.value) return
    kind.value = value.kind_key ?? `own:${value.kind_id}`
    year.value = value.tax_year === null ? '' : String(value.tax_year)
    note.value = value.note
    filled.value = true
  },
  { immediate: true },
)

const kindOptions = computed(() => [
  { value: '', label: t('tax.dialog.chooseKind') },
  ...taxKindKeys.map((key) => ({ value: key, label: t(`taxKind.${key}`) })),
  ...(kinds.data.value?.items ?? []).map((item) => ({ value: `own:${item.id}`, label: item.name })),
])

const description = computed(() =>
  target.value
    ? t('tax.dialog.description', {
        name: target.value.counterparty || t('transactions.noCounterparty'),
        date: day(target.value.bookingDate),
        amount: signedMoney(target.value.amount, target.value.currency),
      })
    : '',
)
const busy = computed(() => !filled.value || addTaxMark.isLoading.value || changeTaxMark.isLoading.value)

async function submit() {
  const taxYear = parseTaxYear(year.value)
  errors.value = {
    kind: kind.value ? undefined : messageKey('form.required'),
    year: taxYear === undefined ? messageKey('tax.dialog.yearInvalid') : undefined,
  }
  if (!target.value || !kind.value || taxYear === undefined) return
  const own = kind.value.startsWith('own:')
  const values = {
    kind_key: own ? null : (kind.value as TaxKindKey),
    kind_id: own ? kind.value.slice(4) : null,
    note: note.value.trim(),
    tax_year: taxYear,
  }
  failure.value = null
  try {
    if (markId.value) {
      await changeTaxMark.mutateAsync({ id: markId.value, mark: values })
      open.value = false
    } else {
      const added = await addTaxMark.mutateAsync({ transaction_id: target.value.transactionId, ...values })
      // The dialog stays for the receipts, where the installation keeps files.
      if (storageState.value === 'ready') markId.value = added.id
      else open.value = false
    }
    notify.success(t('tax.dialog.saved'))
  } catch (error) {
    failure.value = error
  }
}

async function upload(file: File | null) {
  errors.value = {}
  failure.value = null
  if (!file || !markId.value) return
  if (file.size > maxReceiptBytes) {
    errors.value = { file: messageKey('tax.receipts.tooLarge') }
    return
  }
  try {
    await addReceipt.mutateAsync({ id: markId.value, file })
    notify.success(t('tax.receipts.added'))
  } catch (error) {
    failure.value = error
  } finally {
    fileKey.value++
  }
}

async function download(receipt: TaxReceipt) {
  failure.value = null
  try {
    const content = body(
      await $api.GET('/v1/tax-receipts/{id}/content', {
        params: { path: { id: receipt.id } },
        parseAs: 'blob',
      }),
    ) as unknown as Blob
    save(content, receipt.name)
  } catch (error) {
    failure.value = error
  }
}

const doomed = ref<TaxReceipt | null>(null)
const receiptOpen = ref(false)
function askReceipt(receipt: TaxReceipt) {
  doomed.value = receipt
  receiptOpen.value = true
}
async function deleteReceipt() {
  if (!doomed.value) return
  try {
    await removeReceipt.mutateAsync(doomed.value.id)
    notify.success(t('tax.receipts.deleted'))
  } catch (error) {
    failure.value = error
  }
}

const removeOpen = ref(false)
const removeText = computed(() =>
  receipts.value.length > 0
    ? t('tax.remove.withReceipts', {
        receipts: t('tax.count.receipts', { count: receipts.value.length }, receipts.value.length),
      })
    : t('tax.remove.text'),
)
async function remove() {
  if (!markId.value) return
  try {
    await removeTaxMark.mutateAsync(markId.value)
    open.value = false
    notify.success(t('tax.remove.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="markId ? t('tax.mark.edit') : t('tax.mark.add')"
    :description="description"
    :submit-label="markId ? t('form.save') : t('tax.mark.add')"
    :busy="busy"
    :failure="failure ?? query.error.value ?? kinds.error.value"
    @submit="submit"
  >
    <SelectField v-model="kind" :label="t('tax.dialog.kind')" :options="kindOptions" :error="errors.kind" />
    <TextField
      v-model="year"
      inputmode="numeric"
      :label="t('tax.dialog.year')"
      :hint="t('tax.dialog.yearHint')"
      :error="errors.year"
      :maxlength="4"
    />
    <TextField v-model="note" :label="t('tax.dialog.note')" :maxlength="500" />

    <section v-if="mark && storageState && storageState !== 'not_configured'" class="flex flex-col gap-3">
      <h3 class="font-semibold">{{ t('tax.receipts.title') }}</h3>
      <p v-if="storageState === 'unavailable'" role="status" class="text-sm">
        {{ t('tax.receipts.unavailable') }}
      </p>
      <p v-if="receipts.length === 0" class="text-sm text-muted-foreground">{{ t('tax.receipts.empty') }}</p>
      <ul v-else class="divide-y rounded-lg border" :aria-label="t('tax.receipts.title')">
        <li v-for="receipt in receipts" :key="receipt.id" class="flex flex-wrap items-center gap-2 p-3">
          <div class="flex min-w-0 flex-1 flex-col">
            <p class="text-sm break-all">{{ receipt.name }}</p>
            <p class="text-xs text-muted-foreground">{{ fileSize(locale, receipt.size_bytes) }}</p>
          </div>
          <UiButton
            v-if="storageState === 'ready'"
            type="button"
            variant="outline"
            size="icon"
            class="max-md:size-11"
            :aria-label="t('tax.receipts.download', { name: receipt.name })"
            @click="download(receipt)"
          >
            <Download aria-hidden="true" />
          </UiButton>
          <UiButton
            type="button"
            variant="outline"
            size="icon"
            class="max-md:size-11"
            :aria-label="t('tax.receipts.delete', { name: receipt.name })"
            @click="askReceipt(receipt)"
          >
            <Trash2 aria-hidden="true" />
          </UiButton>
        </li>
      </ul>
      <template v-if="storageState === 'ready'">
        <p v-if="receipts.length >= maxReceipts" class="text-sm text-muted-foreground">
          {{ t('tax.receipts.full', { count: maxReceipts }) }}
        </p>
        <FileField
          v-else
          :key="fileKey"
          :label="t('tax.receipts.add')"
          :hint="t('tax.receipts.hint')"
          :accept="receiptTypes"
          :error="errors.file"
          :required="false"
          @select="upload"
        />
        <p role="status" class="text-sm empty:hidden">
          {{ addReceipt.isLoading.value ? t('tax.receipts.uploading') : '' }}
        </p>
      </template>
    </section>

    <div v-if="markId">
      <UiButton type="button" variant="ghost" class="underline max-md:h-11" @click="removeOpen = true">
        {{ t('tax.remove.action') }}
      </UiButton>
    </div>
  </FormDialog>
  <ConfirmDialog
    v-model:open="receiptOpen"
    :title="t('tax.receipts.confirmTitle', { name: doomed?.name ?? '' })"
    :description="t('tax.receipts.confirmText')"
    :confirm-label="t('tax.receipts.confirm')"
    @confirm="deleteReceipt"
  />
  <ConfirmDialog
    v-model:open="removeOpen"
    :title="t('tax.remove.title')"
    :description="removeText"
    :confirm-label="t('tax.remove.action')"
    @confirm="remove"
  />
</template>
