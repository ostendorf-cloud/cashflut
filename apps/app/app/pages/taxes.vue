<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { Download } from '@lucide/vue'
import type { TaxMark } from '@cashflut/api-client'

const { t } = useI18n()
const { titleOf } = useTitle()
const route = useRoute()
const router = useRouter()
const localePath = useLocalePath()
const { $api } = useNuxtApp()
const notify = useNotify()
const save = useSaveFile()
const { day, money } = useFormat()
useHead({ title: () => t('tax.title') })

const years = useTaxYearsQuery()
const current = new Date().getFullYear()
// The year lives in the address, so a reload and a shared link show the same one.
const year = computed(
  () => yearOfQuery(route.query.year) ?? defaultYear(years.data.value?.items ?? [], current),
)
const chosen = computed({
  get: () => String(year.value),
  set: (value: string) => void router.replace({ query: { year: value } }),
})
const options = computed(() =>
  yearChoices(years.data.value?.items ?? [], year.value, current).map((item) => ({
    value: String(item),
    label: String(item),
  })),
)

const query = useTaxMarksQuery(year)
const marks = computed(() => query.data.value?.items ?? [])
const status = computed<ViewStatus>(() => {
  // A year without marks is content: the own kinds stay on the page.
  const picked = pickViewStatus(query.status.value, marks.value.length)
  return picked === 'empty' ? 'content' : picked
})

const marking = ref<TaxMarkTarget | null>(null)
const kindName = (mark: TaxMark) => (mark.kind_key ? t(`taxKind.${mark.kind_key}`) : (mark.kind_name ?? ''))

const downloading = ref(false)
async function download() {
  downloading.value = true
  try {
    const content = body(
      await $api.GET('/v1/exports/tax-years/{year}', {
        params: { path: { year: year.value }, query: { reporting: 'EUR' } },
        parseAs: 'blob',
      }),
    ) as unknown as Blob
    save(content, `taxes-${year.value}.zip`)
  } catch (error) {
    notify.failure(error)
  } finally {
    downloading.value = false
  }
}
const euro = 'EUR'
</script>

<template>
  <ViewFrame
    :title="t('tax.title')"
    :description="t('tax.description', { product })"
    :status="status"
    :error="query.error.value"
    :empty-title="t('tax.empty.title', { year })"
    :empty-text="t('tax.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <UiButton class="max-md:h-11" :disabled="downloading || marks.length === 0" @click="download">
        <Download aria-hidden="true" />
        {{ t('tax.download', { year }) }}
      </UiButton>
    </template>
    <template #filters>
      <SelectField v-model="chosen" class="max-w-40" :label="t('tax.year')" :options="options" />
    </template>

    <ExcludedBookings :count="marks.filter((mark) => !mark.amount_eur).length" />
    <UiEmpty v-if="marks.length === 0" class="border border-dashed">
      <UiEmptyHeader>
        <UiEmptyTitle>{{ t('tax.empty.title', { year }) }}</UiEmptyTitle>
        <UiEmptyDescription>{{ t('tax.empty.text') }}</UiEmptyDescription>
      </UiEmptyHeader>
      <UiEmptyContent>
        <UiButton as-child class="max-md:h-11">
          <NuxtLink :to="localePath('/transactions')">{{ t('tax.empty.action') }}</NuxtLink>
        </UiButton>
      </UiEmptyContent>
    </UiEmpty>
    <ul
      v-else
      class="divide-y overflow-hidden rounded-lg border bg-card"
      :aria-label="t('tax.list', { year })"
    >
      <li v-for="mark in marks" :key="mark.id" class="flex items-start justify-between gap-4 p-4">
        <div class="flex min-w-0 flex-1 flex-col gap-0.5">
          <p class="font-medium break-words">
            {{ titleOf(mark) }}
          </p>
          <p class="text-xs break-words text-muted-foreground">
            <time :datetime="mark.booking_date">{{ day(mark.booking_date) }}</time>
            <template v-if="mark.account_name"> · {{ mark.account_name }}</template>
          </p>
          <p class="text-sm break-words">{{ kindName(mark) }}</p>
          <p v-if="mark.note" class="text-sm break-words text-muted-foreground">{{ mark.note }}</p>
          <p v-if="mark.receipts.length > 0" class="text-sm text-muted-foreground">
            {{ t('tax.count.receipts', { count: mark.receipts.length }, mark.receipts.length) }}
          </p>
          <p v-if="!mark.transaction_visible" class="text-sm">{{ t('tax.hidden') }}</p>
          <div>
            <p v-if="hasPurchaseShare(mark)">
              {{
                t('repayment.tax', {
                  personal: money(
                    mark.personal_eur ?? mark.personal,
                    mark.personal_eur ? euro : mark.currency,
                  ),
                  repaid: money(mark.repaid_eur ?? mark.repaid, mark.repaid_eur ? euro : mark.currency),
                  remaining: money(
                    mark.remaining_eur ?? mark.remaining,
                    mark.remaining_eur ? euro : mark.currency,
                  ),
                })
              }}
            </p>
            <UiButton
              variant="outline"
              size="sm"
              class="mt-1 max-md:h-11"
              @click="marking = taxTargetOfMark(mark)"
            >
              {{ t('tax.mark.edit') }}
              <span class="sr-only"> {{ titleOf(mark) }}, {{ day(mark.booking_date) }} </span>
            </UiButton>
          </div>
        </div>
        <div class="shrink-0 font-semibold tabular-nums">
          <div class="text-right">
            <SignedAmount
              :transfer="mark.own_transfer"
              :amount="mark.amount_eur ?? mark.amount"
              :currency="mark.amount_eur ? euro : mark.currency"
            />
            <p v-if="mark.amount_eur && mark.currency !== euro" class="text-xs text-muted-foreground">
              {{ money(mark.amount, mark.currency) }}
            </p>
          </div>
        </div>
      </li>
    </ul>
    <TaxKinds />

    <template #dialogs>
      <TaxMarkDialog v-model:target="marking" />
    </template>
  </ViewFrame>
</template>
