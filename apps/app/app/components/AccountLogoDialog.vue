<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert } from '@lucide/vue'
import { ApiError, type Account, type Bank } from '@cashflut/api-client'

// The logo of an account: its bank from the list, or a picture that goes before it. Every change is
// stored at once, so there is nothing to submit. The bank of a connected account comes from its
// connection, so there a person can only remove a picture from before.
const props = defineProps<{ account: Account }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const localePath = useLocalePath()
const notify = useNotify()
const textOf = useErrorText()
const { chooseBank, uploadPicture, removePicture } = useMutations()

const country = ref<string | null>(null)
const bank = ref<Bank | null>(null)
const missing = ref(false)
const error = ref('')
const failure = ref<unknown>(null)
const fileKey = ref(0)
const confirmOpen = ref(false)

const applications = useApplicationsQuery()
const selectedAccess = ref('')
const accesses = computed(() => applications.data.value?.items ?? [])
const application = computed(() =>
  accesses.value.length === 1 ? accesses.value[0] : accesses.value.find((a) => a.id === selectedAccess.value),
)
watch(application, () => {
  bank.value = null
})
const storage = useFileStorageQuery(() => open.value)
const storageState = computed(() => storage.data.value?.state)
const failureText = computed(() => (failure.value ? textOf(failure.value) : ''))

function clear() {
  error.value = ''
  failure.value = null
}
watch(open, () => {
  bank.value = null
  clear()
  country.value = props.account.institution?.country ?? null
  missing.value = false
})

/** Sends one change and says how it went. */
async function store(change: () => Promise<unknown>, done: string) {
  clear()
  try {
    await change()
    notify.success(done)
    return true
  } catch (thrown) {
    failure.value = thrown
    return false
  }
}

async function choose() {
  const selected = bank.value
  missing.value = !selected
  if (!selected) return
  const institution = { name: selected.name, country: selected.country }
  await store(
    () => chooseBank.mutateAsync({ id: props.account.id, institution }),
    t('account.logo.bank.saved', { bank: selected.name }),
  )
}

const clearBank = () =>
  store(
    () => chooseBank.mutateAsync({ id: props.account.id, institution: null }),
    t('account.logo.bank.removed'),
  )

async function upload(file: File | null) {
  clear()
  if (!file) return
  if (file.size > maxPictureBytes) {
    error.value = messageKey('account.logo.picture.tooLarge')
    return
  }
  try {
    await uploadPicture.mutateAsync({ id: props.account.id, file })
    notify.success(t('account.logo.picture.saved'))
  } catch (thrown) {
    // The general texts of these codes name the limits of a document.
    const code = thrown instanceof ApiError ? thrown.code : null
    if (code === 'too_large') error.value = messageKey('account.logo.picture.tooLarge')
    else if (code === 'file_type_unsupported') error.value = messageKey('account.logo.picture.unsupported')
    else failure.value = thrown
  } finally {
    fileKey.value++
  }
}

async function remove() {
  const { connected, id } = props.account
  const removed = await store(() => removePicture.mutateAsync(id), t('account.logo.picture.removed'))
  if (removed && connected) open.value = false
}
</script>

<template>
  <UiDialog v-model:open="open">
    <CustomDialogContent :close-label="t('dialog.close')" class="max-h-dvh overflow-y-auto sm:max-w-lg">
      <UiDialogHeader>
        <UiDialogTitle>{{ t('account.logo.action') }}</UiDialogTitle>
        <UiDialogDescription>
          {{ account.connected ? t('account.logo.connected') : t('account.logo.description') }}
        </UiDialogDescription>
      </UiDialogHeader>
      <UiAlert v-if="failureText" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ failureText }}</UiAlertDescription>
      </UiAlert>

      <section v-if="!account.connected" class="flex min-w-0 flex-col gap-3">
        <h3 class="font-semibold">{{ t('account.logo.bank.title') }}</h3>
        <div v-if="account.institution" class="flex flex-wrap items-center justify-between gap-3">
          <p class="flex min-w-0 items-center gap-3">
            <BankLogo :bank="account" />
            <span class="min-w-0 wrap-anywhere">{{ account.institution.name }}</span>
          </p>
          <UiButton
            variant="outline"
            class="max-md:h-11"
            :disabled="chooseBank.isLoading.value"
            @click="clearBank"
          >
            {{ t('account.logo.bank.remove') }}
          </UiButton>
        </div>
        <div v-if="accesses.length > 1" class="space-y-2">
          <p>{{ t('banks.application.choose') }}</p>
          <UiButton
            v-for="access in accesses"
            :key="access.id"
            :aria-pressed="selectedAccess === access.id"
            variant="outline"
            @click="selectedAccess = access.id"
            >{{ access.name }}</UiButton
          >
        </div>
        <BankPicker
          v-if="application"
          :key="application.id"
          v-model:country="country"
          v-model:bank="bank"
          v-model:missing="missing"
          :registration="application.id"
        >
          <UiButton class="max-md:h-11" :disabled="chooseBank.isLoading.value" @click="choose">
            {{ t('account.logo.bank.save') }}
          </UiButton>
        </BankPicker>
        <template v-else-if="applications.data.value && !accesses.length">
          <p class="text-sm text-muted-foreground">{{ t('account.logo.bank.noApplication') }}</p>
          <p>
            <NuxtLink
              :to="localePath('/connections')"
              class="inline-block py-1 text-sm underline underline-offset-4"
            >
              {{ t('account.delete.toBankAccess') }}
            </NuxtLink>
          </p>
        </template>
        <template v-else-if="applications.error.value">
          <p role="alert" class="text-sm">{{ textOf(applications.error.value) }}</p>
          <UiButton variant="outline" class="self-start max-md:h-11" @click="applications.refetch()">
            {{ t('states.error.retry') }}
          </UiButton>
        </template>
        <div v-else role="status">
          <span class="sr-only">{{ t('states.loading') }}</span>
          <UiSkeleton class="h-9" />
        </div>
      </section>

      <section class="flex min-w-0 flex-col gap-3">
        <h3 class="font-semibold">{{ t('account.logo.picture.title') }}</h3>
        <div v-if="account.picture_id" class="flex flex-wrap items-center justify-between gap-3">
          <BankLogo :account="account" />
          <UiButton
            variant="outline"
            class="max-md:h-11"
            :disabled="removePicture.isLoading.value"
            @click="confirmOpen = true"
          >
            {{ t('account.logo.picture.remove') }}
          </UiButton>
        </div>
        <template v-if="!account.connected">
          <FileField
            v-if="storageState === 'ready'"
            :key="fileKey"
            :label="t('account.logo.picture.add')"
            :hint="t('account.logo.picture.hint')"
            :accept="pictureTypes"
            :error="error || undefined"
            :required="false"
            @select="upload"
          />
          <p v-else-if="storageState" role="status" class="text-sm text-muted-foreground">
            {{
              storageState === 'unavailable'
                ? t('account.logo.picture.unavailable')
                : t('account.logo.picture.noStore')
            }}
          </p>
          <template v-else-if="storage.error.value">
            <p role="alert" class="text-sm">{{ textOf(storage.error.value) }}</p>
            <UiButton variant="outline" class="self-start max-md:h-11" @click="storage.refetch()">
              {{ t('states.error.retry') }}
            </UiButton>
          </template>
          <p role="status" class="text-sm empty:hidden">
            {{ uploadPicture.isLoading.value ? t('account.logo.picture.uploading') : '' }}
          </p>
        </template>
      </section>
    </CustomDialogContent>
  </UiDialog>
  <ConfirmDialog
    v-model:open="confirmOpen"
    :title="t('account.logo.picture.confirmTitle')"
    :description="t('account.logo.picture.confirmText')"
    :confirm-label="t('account.logo.picture.remove')"
    @confirm="remove"
  />
</template>
