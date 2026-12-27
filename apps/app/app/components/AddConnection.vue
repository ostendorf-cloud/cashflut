<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ComboboxVirtualizer } from 'reka-ui'
import type { Directive } from 'vue'

const props = defineProps<{ registration: string }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const textOf = useErrorText()
const notify = useNotify()
const { addConnection } = useMutations()
const consent = useConsent()

const countries = useBankCountriesQuery(props.registration)
const codes = computed(() => countries.data.value?.items ?? [])
const fallback = computed(() => countries.status.value !== 'pending' && !codes.value.length)
const options = computed(() => countryOptions(fallback.value ? ['DE'] : codes.value, locale.value))
const country = computed({
  get() {
    const requested = parseCountry(route.query.country)
    return requested && codes.value.includes(requested) ? requested : (options.value[0]?.value ?? '')
  },
  set(value: string) {
    void router.replace({ query: { ...route.query, country: value } })
  },
})

const banks = useBanksQuery(props.registration, country)
const catalog = computed(() => bankCatalog(banks.data.value?.items ?? [], locale.value))
const status = computed(() => pickViewStatus(banks.status.value, catalog.value.length))
const id = useId()
const open = ref(false)
const search = ref('')
const bank = ref<string | null>(null)
const bankError = ref(false)
const matches = computed(() => searchBanks(catalog.value, search.value).map((item) => item.name))

// Rows can wrap when text is enlarged. Let the virtualizer observe their actual height.
const vMeasure: Directive<HTMLElement, { measureElement: (element: HTMLElement) => void }> = {
  mounted(element, { value }) {
    value.measureElement(element)
  },
}

function clearChoice() {
  bank.value = null
  bankError.value = false
}

const selectedBank = computed(
  () =>
    catalog.value.find(({ bank: item }) => item.country === country.value && item.name === bank.value)?.bank,
)

watch(catalog, () => {
  if (bank.value && !selectedBank.value) {
    search.value = ''
    clearChoice()
  }
})

watch(country, () => {
  open.value = false
  search.value = ''
  clearChoice()
})

function select(value: unknown) {
  if (typeof value !== 'string') return
  bank.value = search.value = value
  bankError.value = false
}

async function connect() {
  const selected = selectedBank.value
  bankError.value = !selected
  if (!selected) return
  try {
    const connection = await addConnection.mutateAsync({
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
      <SelectField
        v-model="country"
        :label="t('banks.add.country')"
        :options="options"
        :disabled="!country"
      />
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

      <div v-if="!country || status === 'loading'" role="status">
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
        <UiField>
          <UiFieldLabel :for="id">{{ t('banks.add.bank') }}</UiFieldLabel>
          <UiCombobox
            :key="country"
            :model-value="bank"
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
                :aria-invalid="bankError"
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
              <div
                class="max-h-[min(16rem,var(--reka-combobox-content-available-height,16rem))] overflow-y-auto"
              >
                <ComboboxVirtualizer v-slot="{ option, virtualizer }" :options="matches" :estimate-size="44">
                  <UiComboboxItem
                    v-measure="virtualizer"
                    :value="option"
                    class="min-h-11 w-full wrap-anywhere"
                    >{{ option }}</UiComboboxItem
                  >
                </ComboboxVirtualizer>
              </div>
            </UiComboboxList>
          </UiCombobox>
          <UiFieldDescription :id="id + '-hint'">{{ t('banks.add.hint') }}</UiFieldDescription>
          <p role="status" class="text-sm">{{ !matches.length ? t('banks.add.noMatch') : '' }}</p>
        </UiField>
        <p v-if="bankError" role="alert" class="text-sm text-destructive">
          {{ t('banks.add.bankMissing') }}
        </p>
        <UiButton
          type="button"
          class="max-w-full whitespace-normal wrap-anywhere max-md:h-auto max-md:min-h-11"
          :disabled="addConnection.isLoading.value || consent.busy.value"
          @click="connect"
        >
          {{ t('banks.add.connect') }}
        </UiButton>
      </div>
    </UiCardContent>
  </UiCard>
</template>
