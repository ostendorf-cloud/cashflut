<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'
import { rateInput, taxInput } from '~/utils/interest'

const props = defineProps<{ space: string; household?: boolean }>()
const { t, locale } = useI18n()
const notify = useNotify()
const query = useInterestTaxQuery(() => props.space)
const { saveInterestTax } = useMutations()
const id = useId()
const form = ref<Schemas['InterestTaxSettings']>()
const invalid = ref(false)
const dirty = ref(false)
const reviewed = ref(false)
function reset(v: Schemas['InterestTaxSettings']) {
  form.value = {
    ...v,
    rate: rateInput(locale.value, v.rate),
    annual_allowance: rateInput(locale.value, v.annual_allowance),
    remaining_allowance: rateInput(locale.value, v.remaining_allowance),
  }
  reviewed.value = v.enabled
  dirty.value = false
  invalid.value = false
}
watch(
  query.data,
  (v) => {
    if (v && !dirty.value) reset(v)
  },
  { immediate: true },
)
async function save() {
  const stored = query.data.value
  if (!form.value || !stored) return
  const settings = form.value.enabled ? taxInput(locale.value, form.value) : { ...stored, enabled: false }
  invalid.value = !settings
  if (!settings || (settings.enabled && !reviewed.value)) return
  try {
    reset(await saveInterestTax.mutateAsync({ id: props.space, settings }))
    notify.success(t('interestTax.saved'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <form v-if="form" class="flex flex-col gap-3" @input="dirty = true" @submit.prevent="save">
    <div class="flex min-h-11 items-center gap-3">
      <UiSwitch :id="id" v-model="form.enabled" @update:model-value="dirty = true" />
      <UiLabel :for="id">{{ household ? t('interestTax.household') : t('interestTax.personal') }}</UiLabel>
    </div>
    <p class="text-sm text-muted-foreground">
      {{ household ? t('interestTax.shared') : t('interestTax.private') }}
    </p>
    <template v-if="form.enabled">
      <div class="grid gap-3 sm:grid-cols-2">
        <TextField v-model="form.rate" :label="t('interestTax.rate')" inputmode="decimal" required />
        <TextField
          v-model="form.annual_allowance"
          :label="t('interestTax.annual')"
          inputmode="decimal"
          required
        />
        <TextField
          v-model="form.remaining_allowance"
          :label="t('interestTax.left', { year: String(form.remaining_year) })"
          inputmode="decimal"
          required
        />
      </div>
      <p class="text-sm text-muted-foreground">{{ t('interestTax.manual') }}</p>
      <div v-if="!query.data.value?.enabled" class="flex items-center gap-2">
        <UiCheckbox :id="id + '-review'" v-model="reviewed" />
        <UiLabel :for="id + '-review'">{{ t('interestTax.review') }}</UiLabel>
      </div>
      <p v-if="invalid" role="alert">{{ t('interestTax.invalid') }}</p>
    </template>
    <UiButton
      class="self-start"
      type="submit"
      :disabled="!dirty || saveInterestTax.isLoading.value || (form.enabled && !reviewed)"
      >{{ t('form.save') }}</UiButton
    >
  </form>
  <UiButton v-else-if="query.status.value === 'error'" variant="outline" @click="query.refetch()">{{
    t('states.error.retry')
  }}</UiButton>
  <UiSkeleton v-else class="h-16" />
</template>
