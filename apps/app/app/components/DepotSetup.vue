<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The steps to an own integration at Parqet. After the first one they are folded away.
defineProps<{ redirectUrl: string; another: boolean }>()
const { t } = useI18n()
const textOf = useErrorText()
const { addDepot } = useMutations()
const access = useDepotAccess()

const clientId = ref('')
const idError = ref<string>()
const failure = ref<unknown>(null)
const form = ref<HTMLFormElement>()

async function connect() {
  const value = clientId.value.trim()
  idError.value = undefined
  if (!value) idError.value = messageKey('form.required')
  else if (!isClientId(value)) idError.value = messageKey('depots.setup.clientIdInvalid')
  if (idError.value) {
    void nextTick(() => form.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus())
    return
  }
  failure.value = null
  try {
    const connection = await addDepot.mutateAsync(value)
    clientId.value = ''
    await access.start(connection.id)
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <UiCard>
    <UiCardContent>
      <component :is="another ? 'details' : 'div'" class="flex min-w-0 flex-col gap-4">
        <component
          :is="another ? 'summary' : 'h3'"
          class="font-semibold"
          :class="{ 'min-h-6 cursor-pointer max-md:min-h-11': another }"
        >
          {{ another ? t('depots.setup.another') : t('depots.setup.title') }}
        </component>
        <ol class="flex min-w-0 list-decimal flex-col gap-4 pl-5" :class="{ 'mt-4': another }">
          <li class="text-sm">{{ t('depots.setup.broker') }}</li>
          <li>
            <div class="flex min-w-0 flex-col gap-2">
              <p class="text-sm">
                {{ t('depots.setup.integration') }}
                <a
                  href="https://developer.parqet.com/docs/build-your-first-parqet-integration"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="underline underline-offset-4"
                  >{{ t('depots.setup.guide') }}<span class="sr-only"> {{ t('legal.newTab') }}</span></a
                >
              </p>
              <CopyBlock :label="t('depots.setup.redirect')" :value="redirectUrl" />
            </div>
          </li>
          <li>
            <div class="flex flex-col gap-3">
              <p class="text-sm">{{ t('depots.setup.enter') }}</p>
              <form ref="form" novalidate class="flex flex-col items-start gap-4" @submit.prevent="connect">
                <UiAlert v-if="failure" variant="destructive" role="alert">
                  <UiAlertDescription>{{ textOf(failure) }}</UiAlertDescription>
                </UiAlert>
                <TextField v-model="clientId" :label="t('depots.setup.clientId')" :error="idError" required />
                <UiButton
                  type="submit"
                  class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
                  :disabled="addDepot.isLoading.value || access.busy.value"
                >
                  {{ t('depots.setup.connect') }}
                </UiButton>
              </form>
            </div>
          </li>
        </ol>
      </component>
    </UiCardContent>
  </UiCard>
</template>
