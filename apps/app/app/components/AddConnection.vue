<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Bank } from '@cashflut/api-client'

const props = defineProps<{ registration: string }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const notify = useNotify()
const { addConnection } = useMutations()
const consent = useConsent()

const country = computed({
  get: () => parseCountry(route.query.country),
  set(value) {
    void router.replace({ query: { ...route.query, country: value ?? undefined } })
  },
})
const bank = ref<Bank | null>(null)
const missing = ref(false)

async function connect() {
  const selected = bank.value
  missing.value = !selected
  if (!selected) return
  try {
    const connection = await addConnection.mutateAsync({
      bank_application_id: props.registration,
      bank_name: selected.name,
      bank_country: selected.country,
    })
    await consent.start(connection.id)
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <UiCard>
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('banks.add.title') }}</h2>
      <UiCardDescription>{{ t('banks.add.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-4">
      <BankPicker
        v-model:country="country"
        v-model:bank="bank"
        v-model:missing="missing"
        :registration="registration"
      >
        <UiButton
          type="button"
          class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          :disabled="addConnection.isLoading.value || consent.busy.value"
          @click="connect"
        >
          {{ t('banks.add.connect') }}
        </UiButton>
      </BankPicker>
    </UiCardContent>
  </UiCard>
</template>
