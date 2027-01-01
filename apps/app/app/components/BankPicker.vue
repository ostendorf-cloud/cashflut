<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Bank } from '@cashflut/api-client'
import { ComboboxVirtualizer } from 'reka-ui'
import type { Directive } from 'vue'

// The choice of a country and one of its banks. The slot takes the button that uses the choice, and
// shows only when there are banks. The parent sets `missing` when it needs a bank and has none.
const props = defineProps<{ registration: string }>()
const country = defineModel<string | null>('country', { required: true })
const bank = defineModel<Bank | null>('bank', { required: true })
const missing = defineModel<boolean>('missing', { required: true })
const { t, locale } = useI18n()
const textOf = useErrorText()

const countries = useBankCountriesQuery(props.registration)
const codes = computed(() => countries.data.value?.items ?? [])
const fallback = computed(() => countries.status.value !== 'pending' && !codes.value.length)
const options = computed(() => countryOptions(fallback.value ? ['DE'] : codes.value, locale.value))
const shown = computed({
  get() {
    const requested = country.value
    return requested && codes.value.includes(requested) ? requested : (options.value[0]?.value ?? '')
  },
  set(value: string) {
    country.value = value
  },
})

const banks = useBanksQuery(props.registration, shown)
const catalog = computed(() => bankCatalog(banks.data.value?.items ?? [], locale.value))
const status = computed(() => pickViewStatus(banks.status.value, catalog.value.length))
const id = useId()
const open = ref(false)
const search = ref('')
const name = ref<string | null>(null)
const byName = computed(() => new Map(catalog.value.map(({ bank: item }) => [item.name, item])))
const matches = computed(() => searchBanks(catalog.value, search.value).map((item) => item.name))

// Rows can wrap when text is enlarged. Let the virtualizer observe their actual height.
const vMeasure: Directive<HTMLElement, { measureElement: (element: HTMLElement) => void }> = {
  mounted(element, { value }) {
    value.measureElement(element)
  },
}

function clearChoice() {
  name.value = null
  missing.value = false
}

const selected = computed(
  () =>
    catalog.value.find(({ bank: item }) => item.country === shown.value && item.name === name.value)?.bank,
)
watch(selected, (value) => {
  bank.value = value ?? null
})

watch(catalog, () => {
  if (name.value && !selected.value) {
    search.value = ''
    clearChoice()
  }
})

watch(shown, () => {
  open.value = false
  search.value = ''
  clearChoice()
})

function select(value: unknown) {
  if (typeof value !== 'string') return
  name.value = search.value = value
  missing.value = false
}
</script>

<template>
  <SelectField v-model="shown" :label="t('banks.add.country')" :options="options" :disabled="!shown" />
  <UiAlert v-if="fallback" role="alert">
    <UiAlertDescription>
      <p>{{ t('banks.add.fallback') }}</p>
      <UiButton
        variant="outline"
        class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        :disabled="countries.isLoading.value"
        @click="countries.refetch()"
      >
        {{ t('banks.add.retryCountries') }}
      </UiButton>
    </UiAlertDescription>
  </UiAlert>

  <div v-if="!shown || status === 'loading'" role="status">
    <span class="sr-only">{{ t('states.loading') }}</span>
    <UiSkeleton class="h-9" />
  </div>
  <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
    <UiAlertDescription>
      <p>{{ textOf(banks.error.value) }}</p>
      <UiButton
        variant="outline"
        size="sm"
        class="mt-3 max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
        @click="banks.refetch()"
      >
        {{ t('states.error.retry') }}
      </UiButton>
    </UiAlertDescription>
  </UiAlert>
  <p v-else-if="status === 'empty'" class="text-sm text-muted-foreground">{{ t('banks.add.none') }}</p>
  <div v-else class="flex flex-col items-start gap-3">
    <UiField class="max-w-[45rem]">
      <UiFieldLabel :for="id">{{ t('banks.add.bank') }}</UiFieldLabel>
      <UiCombobox
        :key="shown"
        :model-value="name"
        :open="open && matches.length > 0"
        ignore-filter
        open-on-click
        open-on-focus
        :reset-search-term-on-blur="false"
        :reset-search-term-on-select="false"
        @update:open="open = $event"
        @update:model-value="select"
      >
        <UiComboboxAnchor
          class="w-full rounded-md border focus-within:ring-2 focus-within:ring-ring [&>div]:h-11"
        >
          <UiComboboxInput
            :id="id"
            v-model="search"
            class="h-11 min-w-0"
            autocomplete="off"
            :aria-invalid="missing"
            :aria-describedby="id + '-hint'"
            :placeholder="t('banks.add.search')"
            @input="clearChoice"
          />
        </UiComboboxAnchor>
        <UiComboboxList
          v-if="matches.length"
          :aria-label="t('banks.add.bank')"
          class="w-(--reka-combobox-trigger-width)"
        >
          <!-- Bound the first render before the popover has measured the available space. -->
          <div class="max-h-[min(16rem,var(--reka-combobox-content-available-height,16rem))] overflow-y-auto">
            <ComboboxVirtualizer v-slot="{ option, virtualizer }" :options="matches" :estimate-size="52">
              <UiComboboxItem v-measure="virtualizer" :value="option" class="min-h-11 w-full wrap-anywhere"
                ><BankLogo :bank="byName.get(option)" /><span class="min-w-0">{{
                  option
                }}</span></UiComboboxItem
              >
            </ComboboxVirtualizer>
          </div>
        </UiComboboxList>
      </UiCombobox>
      <UiFieldDescription :id="id + '-hint'">{{ t('banks.add.hint') }}</UiFieldDescription>
      <p role="status" class="text-sm">{{ !matches.length ? t('banks.add.noMatch') : '' }}</p>
    </UiField>
    <p v-if="missing" role="alert" class="text-sm text-destructive">
      {{ t('banks.add.bankMissing') }}
    </p>
    <slot />
  </div>
</template>
