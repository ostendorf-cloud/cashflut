<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import type { Contract, ContractDocument } from '@cashflut/api-client'

// The documents kept at one contract. Every change is stored at once, so there is nothing to submit.
const props = defineProps<{ contract: Contract | null }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { $api } = useNuxtApp()
const notify = useNotify()
const session = useSessionStore()
const save = useSaveFile()
const textOf = useErrorText()
const { addDocument, removeDocument } = useMutations()

const error = ref('')
const failure = ref<unknown>(null)
const fileKey = ref(0)

const query = useContractDocumentsQuery(() => (open.value ? (props.contract?.id ?? null) : null))
const documents = computed(() => query.data.value?.items ?? [])
const storage = useFileStorageQuery(() => open.value)
const storageState = computed(() => storage.data.value?.state)
const failureText = computed(() => (failure.value ? textOf(failure.value) : ''))
const seenBy = computed(() =>
  session.household && props.contract?.space_id === session.household.id
    ? t('contracts.documents.household', { household: session.household.name })
    : t('contracts.documents.ownOnly'),
)

watch(open, () => {
  error.value = ''
  failure.value = null
})

async function upload(file: File | null) {
  error.value = ''
  failure.value = null
  if (!file || !props.contract) return
  if (file.size > maxFileBytes) {
    error.value = messageKey('contracts.documents.tooLarge')
    return
  }
  try {
    await addDocument.mutateAsync({ id: props.contract.id, file })
    notify.success(t('contracts.documents.added'))
  } catch (thrown) {
    failure.value = thrown
  } finally {
    fileKey.value++
  }
}

async function download(document: ContractDocument) {
  failure.value = null
  try {
    const content = body(
      await $api.GET('/v1/contract-documents/{id}/content', {
        params: { path: { id: document.id } },
        parseAs: 'blob',
      }),
    ) as unknown as Blob
    save(content, document.name)
  } catch (thrown) {
    failure.value = thrown
  }
}

const doomed = ref<ContractDocument | null>(null)
const confirmOpen = ref(false)
function ask(document: ContractDocument) {
  doomed.value = document
  confirmOpen.value = true
}
async function remove() {
  if (!doomed.value) return
  failure.value = null
  try {
    await removeDocument.mutateAsync(doomed.value.id)
    notify.success(t('contracts.documents.deleted'))
  } catch (thrown) {
    failure.value = thrown
  }
}
</script>

<template>
  <UiDialog v-model:open="open">
    <CustomDialogContent :close-label="t('dialog.close')" class="max-h-dvh overflow-y-auto sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle class="break-words">{{ contract?.name }}</UiDialogTitle>
        <UiDialogDescription>{{ seenBy }}</UiDialogDescription>
      </UiDialogHeader>
      <section class="flex min-w-0 flex-col gap-3">
        <h3 class="font-semibold">{{ t('contracts.documents.title') }}</h3>
        <UiAlert v-if="failureText" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>{{ failureText }}</UiAlertDescription>
        </UiAlert>
        <div v-if="query.status.value === 'pending'" role="status">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton class="h-16 w-full" />
        </div>
        <template v-else-if="query.status.value === 'error'">
          <UiAlert variant="destructive" role="alert">
            <CircleAlert />
            <UiAlertDescription>{{ textOf(query.error.value) }}</UiAlertDescription>
          </UiAlert>
          <UiButton variant="outline" class="self-start max-md:h-11" @click="query.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </template>
        <template v-else>
          <p v-if="storageState === 'unavailable'" role="status" class="text-sm">
            {{ t('contracts.documents.unavailable') }}
          </p>
          <p v-if="documents.length === 0" class="text-sm text-muted-foreground">
            {{ t('contracts.documents.empty') }}
          </p>
          <FileList
            v-else
            :label="t('contracts.documents.title')"
            :files="documents"
            :can-download="storageState === 'ready'"
            :download-label="(name) => t('contracts.documents.download', { name })"
            :delete-label="(name) => t('contracts.documents.delete', { name })"
            @download="download"
            @remove="ask"
          />
          <template v-if="storageState === 'ready'">
            <p v-if="documents.length >= maxDocuments" class="text-sm text-muted-foreground">
              {{ t('contracts.documents.full', { count: maxDocuments }) }}
            </p>
            <FileField
              v-else
              :key="fileKey"
              :label="t('contracts.documents.add')"
              :hint="t('contracts.documents.hint')"
              :accept="fileTypes"
              :error="error || undefined"
              :required="false"
              @select="upload"
            />
            <p role="status" class="text-sm empty:hidden">
              {{ addDocument.isLoading.value ? t('contracts.documents.uploading') : '' }}
            </p>
          </template>
        </template>
      </section>
    </CustomDialogContent>
  </UiDialog>
  <ConfirmDialog
    v-model:open="confirmOpen"
    :title="t('contracts.documents.confirmTitle', { name: doomed?.name ?? '' })"
    :description="t('contracts.documents.confirmText')"
    :confirm-label="t('contracts.documents.confirm')"
    @confirm="remove"
  />
</template>
