<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import type { BankApplication } from '@cashflut/api-client'

// The application at Enable Banking: the steps that lead to one, or the one that is stored. The
// private key is read in the browser, sent once and never kept or shown.
const props = defineProps<{ application: BankApplication | null; redirectUrl: string }>()
const { t } = useI18n()
const { dateTime } = useFormat()
const notify = useNotify()
const { addApplication, renameApplication, deleteApplication } = useMutations()

const emit = defineEmits<{ saved: [] }>()
const name = ref(props.application?.name ?? '')
async function rename() {
  if (!props.application || !name.value.trim()) return
  try {
    await renameApplication.mutateAsync({ id: props.application.id, name: name.value.trim() })
    notify.success(t('banks.application.saved'))
  } catch (error) {
    notify.failure(error)
  }
}

const applicationId = ref('')
const privateKey = ref('')
const idError = ref<string>()
const keyError = ref<string>()
const failure = ref<unknown>(null)
const textOf = useErrorText()
const form = ref<HTMLFormElement>()

async function select(file: File | null) {
  privateKey.value = ''
  keyError.value = undefined
  if (!file) return
  const text = file.size > maxKeyLength ? '' : await file.text()
  if (looksLikePrivateKey(text)) privateKey.value = text
  else keyError.value = messageKey('banks.application.keyInvalid')
}

async function save() {
  idError.value = applicationId.value.trim() ? undefined : messageKey('form.required')
  if (!privateKey.value) keyError.value ??= messageKey('banks.application.keyMissing')
  if (idError.value || keyError.value) {
    void nextTick(() => form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
    return
  }
  failure.value = null
  try {
    await addApplication.mutateAsync({
      ...(name.value.trim() ? { name: name.value.trim() } : {}),
      application_id: applicationId.value.trim(),
      private_key: privateKey.value,
    })
    emit('saved')
    applicationId.value = ''
    privateKey.value = ''
    notify.success(t('banks.application.saved'))
  } catch (error) {
    failure.value = error
  }
}

const deleteOpen = ref(false)
async function remove() {
  if (!props.application) return
  try {
    await deleteApplication.mutateAsync(props.application.id)
    notify.success(t('banks.application.deleted'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('banks.application.title') }}</h2>
      <UiCardDescription>{{ t('banks.application.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex min-w-0 flex-col gap-5">
      <template v-if="application">
        <form class="flex flex-wrap items-end gap-3" @submit.prevent="rename">
          <TextField v-model="name" :label="t('banks.application.name')" :maxlength="80" required />
          <UiButton
            variant="outline"
            type="submit"
            :disabled="!name.trim() || renameApplication.isLoading.value"
            >{{ t('banks.application.rename') }}</UiButton
          >
        </form>
        <dl class="grid gap-x-6 gap-y-1 text-sm sm:grid-cols-[9rem_1fr]">
          <dt class="text-muted-foreground">{{ t('banks.application.id') }}</dt>
          <dd class="break-all">{{ application.application_id }}</dd>
          <dt class="text-muted-foreground">{{ t('banks.application.added') }}</dt>
          <dd>{{ dateTime(application.created_at) }}</dd>
        </dl>
        <CopyBlock :label="t('banks.application.redirect')" :value="redirectUrl" />
        <div>
          <UiButton
            variant="outline"
            class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
            @click="deleteOpen = true"
          >
            {{ t('banks.application.delete') }}
          </UiButton>
        </div>
      </template>

      <ol v-else class="flex min-w-0 list-decimal flex-col gap-4 pl-5">
        <li>
          <div class="flex min-w-0 flex-col gap-2">
            <p class="text-sm">
              {{ t('banks.steps.register') }}
              <a
                href="https://enablebanking.com/"
                target="_blank"
                rel="noopener noreferrer"
                class="underline underline-offset-4"
                >{{ t('banks.steps.site') }}<span class="sr-only"> {{ t('legal.newTab') }}</span></a
              >
            </p>
            <CopyBlock :label="t('banks.application.redirect')" :value="redirectUrl" />
          </div>
        </li>
        <li class="text-sm">{{ t('banks.steps.link') }}</li>
        <li>
          <div class="flex flex-col gap-3">
            <p class="text-sm">{{ t('banks.steps.enter') }}</p>
            <form ref="form" novalidate class="flex flex-col items-start gap-4" @submit.prevent="save">
              <UiAlert v-if="failure" variant="destructive" role="alert">
                <UiAlertDescription>{{ textOf(failure) }}</UiAlertDescription>
              </UiAlert>
              <TextField v-model="name" :label="t('banks.application.name')" :maxlength="80" />
              <TextField
                v-model="applicationId"
                :label="t('banks.application.id')"
                :error="idError"
                :maxlength="100"
                required
              />
              <FileField
                :label="t('banks.application.key')"
                :hint="t('banks.application.keyHint', { product })"
                :error="keyError"
                accept=".pem,.key"
                @select="select"
              />
              <UiButton type="submit" class="max-md:h-11" :disabled="addApplication.isLoading.value">
                {{ t('banks.application.save') }}
              </UiButton>
            </form>
          </div>
        </li>
      </ol>

      <ConfirmDialog
        v-model:open="deleteOpen"
        :title="t('banks.application.confirmTitle')"
        :description="t('banks.application.confirmText', { product })"
        :confirm-label="t('banks.application.delete')"
        @confirm="remove"
      />
    </UiCardContent>
  </UiCard>
</template>
