<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Household, Schemas } from '@cashflut/api-client'

const props = defineProps<{ household: Household }>()
type Entry = Schemas['HouseholdPerson']
const { t, locale } = useI18n()
const entryPrefix = 'person:'
const { money, percent, decimal, signedMoney } = useFormat()
const notify = useNotify()
const { add, edit, remove, picture, choices } = useHouseholdEntries()
const accounts = useAccountsQuery()
const sharedAccounts = computed(
  () => accounts.data.value?.items.filter((a) => a.space.id === props.household.id) ?? [],
)
const sharesOpen = ref(false)
const storage = useFileStorageQuery(() => !!props.household.people?.length)
const route = useRoute()
const router = useRouter()
const month = computed({
  get: () =>
    typeof route.query.month === 'string' && isMonth(route.query.month)
      ? route.query.month
      : new Date().toISOString().slice(0, 7),
  set: (value: string) => {
    if (isMonth(value)) void router.replace({ query: { ...route.query, month: value } })
  },
})
const selectedMonth = computed(() =>
  new Intl.DateTimeFormat(locale.value, { month: 'long', timeZone: 'UTC' }).format(
    new Date(month.value + '-01T00:00:00Z'),
  ),
)
const comparison = useComparison(
  () => props.household.id,
  () => month.value,
)
const comparisonRows = computed(() => {
  const shared =
    accounts.data.value?.items.filter(
      (account) => account.space.id === props.household.id && account.enabled !== false,
    ) ?? []
  const lines = comparison.data.value ?? []
  const lengths = contributionLengths(lines)
  return lines.map((line, index) => ({
    tone: reportTone(line.user_id ?? line.person_id!),
    ...line,
    share: commonShare(shared, line),
    name: choices.value.find((c) => c.value === (line.user_id ?? entryPrefix + line.person_id))?.label,
    length: lengths[index]!,
  }))
})
const comparisons = computed(() => {
  const rows = comparisonRows.value
  return [...new Set(rows.map((r) => r.currency))].map((currency) => {
    const lines = rows.filter((r) => r.currency === currency)
    const first = lines[0]!
    const from = lines.find((r) => r.difference && isNegative(r.difference))
    const to = lines.find((r) => r.difference && !isNegative(r.difference))
    const settlement =
      lines.length === 2 &&
      from?.name &&
      to?.name &&
      from.difference &&
      to.difference &&
      sameAmount(opposite(from.difference), to.difference)
        ? { from: from.name, to: to.name, amount: to.difference }
        : undefined
    return {
      currency,
      lines,
      first,
      settlement,
      split:
        lines.every((r) => r.share) && sameAmount(reportSum(...lines.map((r) => r.share!)), '100')
          ? lines
              .filter((r) => !isZeroPercent(r.share!))
              .map((r) => decimal(r.share!))
              .join(t('reports.ratioSeparator'))
          : '',
    }
  })
})
const selected = ref<Entry>()
const portrait = computed(() => props.household.people?.find((p) => p.id === selected.value?.id))
const pictureInput = useId()
const open = ref(false)
const showNumbers = ref(false)
const errorText = useErrorText()
const busy = computed(
  () => add.isLoading.value || edit.isLoading.value || remove.isLoading.value || picture.isLoading.value,
)
defineExpose({ start })
const removing = ref(false)
const failure = ref<unknown>(null)
const name = ref('')
const numbers = ref('')
const color = ref('')
const colorNames = computed(() => ({
  green: t('people.green'),
  red: t('people.red'),
  blue: t('people.blue'),
  orange: t('people.orange'),
}))
const colors = ['green', 'red', 'blue', 'orange'] as const
const replacements = ref<Record<string, string>>({})
const allocations = computed(() =>
  (accounts.data.value?.items ?? []).flatMap((a) => {
    const share = a.person_shares?.find((s) => s.person_id === selected.value?.id)
    return share && !isZeroPercent(share.percent) ? [{ id: a.id, name: a.name, percent: share.percent }] : []
  }),
)
function start(p?: Entry, drop = false) {
  selected.value = p
  showNumbers.value = !!p?.ibans.length
  removing.value = drop
  name.value = p?.name ?? ''
  numbers.value = p?.ibans.join(', ') ?? ''
  color.value = p?.color ?? ''
  replacements.value = {}
  failure.value = null
  open.value = true
}
async function save() {
  if (busy.value) return
  const id = props.household.id
  const p = selected.value
  try {
    if (!p) await add.mutateAsync({ id, name: name.value })
    else if (removing.value) {
      if (!accounts.data.value || accounts.error.value) return
      await remove.mutateAsync({
        id,
        person_id: p.id,
        values: {
          updated_at: p.updated_at,
          allocations: allocations.value.map((a) => ({
            account_id: a.id,
            percent: a.percent,
            ...contributionTarget(replacements.value[a.id] ?? ''),
          })),
        },
      })
    } else
      await edit.mutateAsync({
        id,
        person_id: p.id,
        values: {
          updated_at: p.updated_at,
          name: name.value,
          ibans: numbers.value
            .split(',')
            .map((s) => s.trim())
            .filter(Boolean),
          color: colors.find((c) => c === color.value),
        },
      })
    open.value = false
    notify.success(t('people.saved'))
  } catch (error) {
    failure.value = error
  }
}
const deleting = ref<Entry>()
const confirm = ref(false)
function askPicture(p: Entry) {
  deleting.value = p
  confirm.value = true
}
function upload(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (file && selected.value) void changePicture(selected.value.id, file)
  input.value = ''
}
async function changePicture(id: string, file?: File) {
  try {
    await picture.mutateAsync({ id, file })
    notify.success(t('people.saved'))
    confirm.value = false
  } catch (error) {
    notify.failure(error)
  }
}
</script>
<template>
  <UiCard class="min-w-0 wrap-anywhere">
    <UiCardContent class="flex flex-col gap-4">
      <div class="flex items-center justify-between gap-2 [@media(max-width:500px)]:flex-wrap">
        <h2 class="basis-28 grow font-semibold max-md:text-sm">
          {{ t('people.comparison', { month: selectedMonth }) }}
        </h2>
        <MonthPicker
          class="max-w-full shrink-0 border-0 text-muted-foreground max-md:w-32 max-md:text-xs max-md:[&_button]:size-7"
          :aria-label="t('people.month')"
          :month="month"
          :running="new Date().toISOString().slice(0, 7)"
          @change="month = $event"
        />
      </div>
      <UiButton
        v-if="sharedAccounts.length && !comparisons[0]?.first.shared_cost"
        variant="link"
        class="h-auto p-0"
        @click="sharesOpen = true"
        >{{ t('account.shares.action') }}</UiButton
      >
      <SharesDialog v-model:open="sharesOpen" :household="household" :accounts="sharedAccounts" />
      <UiSkeleton v-if="comparison.isLoading.value" class="h-16" />
      <UiButton v-else-if="comparison.error.value" @click="comparison.refetch()">{{
        t('states.error.retry')
      }}</UiButton>
      <p v-else-if="!comparisons.length">{{ t('people.empty') }}</p>
      <ExcludedBookings :count="comparison.data.value?.[0]?.excluded_bookings" />
      <template v-for="{ currency, lines, first, settlement, split } in comparisons" :key="currency">
        <dl class="flex flex-col gap-2 tabular-nums">
          <div v-if="first.shared_cost" class="flex flex-col-reverse">
            <dt class="text-sm text-muted-foreground">
              {{ split ? t('reports.splitCosts', { split }) : t('reports.sharedCosts') }}
              <UiButton
                v-if="sharedAccounts.length && currency === comparisons[0]?.currency"
                variant="link"
                class="h-auto p-0"
                @click="sharesOpen = true"
                >{{ t('account.shares.action') }}</UiButton
              >
            </dt>
            <dd class="text-3xl font-semibold">{{ money(first.shared_cost, currency) }}</dd>
          </div>
          <div
            v-for="line in lines"
            :key="line.user_id ?? line.person_id"
            class="relative grid gap-1 pt-2"
            :class="{ 'pl-12': line.name }"
          >
            <dt class="flex min-h-6 items-center gap-2 font-medium">
              <HouseholdMark
                v-if="line.name"
                class="absolute top-[calc(50%+0.25rem)] left-0 -translate-y-1/2"
                :identity="line.user_id ?? line.person_id!"
                :name="line.name"
                :person="household.people?.find((p) => p.id === line.person_id)"
              />
              {{ line.name }}
              <span class="ml-auto text-right text-sm text-muted-foreground">
                <strong class="font-semibold text-foreground">{{ money(line.paid, currency) }}</strong>
                {{ t('people.comparisonCost', { cost: money(line.cost, currency) }) }}
              </span>
            </dt>
            <dd>
              <StatisticsBar v-if="line.length > 0" :tone="line.tone" :length="line.length" />
            </dd>
          </div>
          <div v-if="settlement" class="mt-2 flex justify-between gap-2 border-t pt-3">
            <dt>{{ t('counting.settle', { from: settlement.from, to: settlement.to }) }}</dt>
            <dd class="font-semibold">{{ money(settlement.amount, currency) }}</dd>
          </div>
          <div v-else-if="first.balance" class="mt-2 flex justify-between gap-2 border-t pt-3">
            <dt>{{ t('reports.overallDifference') }}</dt>
            <dd class="font-semibold">{{ signedMoney(first.balance, currency) }}</dd>
          </div>
        </dl>
      </template>
      <details v-if="comparisons.length" class="text-sm text-muted-foreground">
        <summary class="cursor-pointer">{{ t('reports.lifetime') }}</summary>
        <template v-for="{ currency, first, lines } in comparisons" :key="currency">
          <p v-if="first.total_shared_cost && first.total_balance">
            {{
              t('reports.total', {
                cost: money(first.total_shared_cost, currency),
                balance: signedMoney(first.total_balance, currency),
              })
            }}
          </p>
          <p v-for="line in lines" :key="line.user_id ?? line.person_id">
            {{ line.name }} ·
            {{
              t('people.all', {
                paid: money(line.total_paid, currency),
                cost: money(line.total_cost, currency),
              })
            }}
            <span v-if="line.total_difference">
              · {{ t('reports.difference') }} {{ signedMoney(line.total_difference, currency) }}</span
            >
          </p>
        </template>
      </details>
    </UiCardContent>
    <CustomDetailPanel
      v-model:open="open"
      :title="removing ? t('people.removeName', { name }) : selected?.name || t('people.add')"
      :description="removing ? t('people.loss') : t('people.hint')"
      :close-label="t('dialog.close')"
    >
      <template v-if="selected" #mark
        ><HouseholdMark :identity="selected.id" :name="selected.name" :person="portrait"
      /></template>
      <form class="grid min-w-0 gap-4" @submit.prevent="save">
        <p v-if="failure" role="alert">{{ errorText(failure) }}</p>
        <template v-if="removing">
          <UiButton v-if="accounts.error.value" type="button" @click="accounts.refetch()">{{
            t('states.error.retry')
          }}</UiButton>
          <SelectField
            v-for="a in allocations"
            :key="a.id"
            :model-value="replacements[a.id] ?? ''"
            :label="a.name + ' · ' + percent(a.percent)"
            :options="[
              { value: '', label: t('account.household.unassigned') },
              ...choices.filter((c) => c.value !== 'person:' + selected?.id),
            ]"
            @update:model-value="replacements[a.id] = $event"
          />
        </template>
        <template v-else>
          <template v-if="selected">
            <div
              v-if="storage.data.value?.state === 'ready' || portrait?.picture_id"
              class="flex flex-wrap items-center gap-3"
            >
              <HouseholdMark :identity="selected.id" :name="selected.name" :person="portrait" />
              <template v-if="storage.data.value?.state === 'ready'">
                <label
                  class="relative cursor-pointer rounded-md border px-3 py-2 text-sm focus-within:ring-2"
                >
                  {{ t('account.logo.picture.add') }}
                  <input
                    type="file"
                    class="absolute inset-0 w-full cursor-pointer opacity-0"
                    :aria-describedby="pictureInput"
                    :accept="pictureTypes"
                    :disabled="busy"
                    @change="upload"
                  />
                </label>
                <span :id="pictureInput" class="flex-1 basis-24 text-xs text-muted-foreground">{{
                  t('people.picture')
                }}</span>
              </template>
            </div>
            <UiButton
              v-if="portrait?.picture_id"
              type="button"
              variant="outline"
              @click="askPicture(selected)"
              >{{ t('account.logo.picture.remove') }}</UiButton
            >
          </template>
          <TextField v-model="name" :label="t('people.name')" :maxlength="100" required />
          <template v-if="selected">
            <UiButton v-if="!showNumbers" type="button" variant="outline" @click="showNumbers = true">{{
              t('people.addNumber')
            }}</UiButton>
            <TextField v-else v-model="numbers" :label="t('people.numbers')" :hint="t('people.numberHint')" />
            <details class="text-sm text-muted-foreground">
              <summary class="cursor-pointer">{{ t('people.color') }} · {{ t('legal.privacy') }}</summary>
              <SelectField
                v-model="color"
                :label="t('people.color')"
                :options="[
                  { value: '', label: t('people.none') },
                  ...colors.map((c) => ({ value: c, label: colorNames[c] })),
                ]"
              />
              <p>{{ t('people.privacy') }}</p>
            </details>
          </template>
        </template>
        <div
          class="grid grid-cols-2 gap-2 [&_button]:h-auto [&_button]:min-h-11 [&_button]:whitespace-normal"
        >
          <UiButton type="button" variant="outline" @click="open = false">{{ t('dialog.cancel') }}</UiButton>
          <UiButton
            type="submit"
            :variant="removing ? 'destructive' : 'default'"
            :disabled="busy || (removing && (!accounts.data.value || !!accounts.error.value))"
            >{{ removing ? t('people.remove') : t('form.save') }}</UiButton
          >
        </div>
        <UiButton
          v-if="selected && !removing"
          type="button"
          variant="ghost"
          class="justify-self-start text-destructive"
          @click="start(selected, true)"
          >{{ t('people.remove') }}</UiButton
        >
      </form></CustomDetailPanel
    >
    <ConfirmDialog
      v-model:open="confirm"
      :title="t('account.logo.picture.confirmTitle')"
      :description="t('people.deletePicture')"
      :confirm-label="t('account.logo.picture.remove')"
      @confirm="deleting && changePicture(deleting.id)"
    />
  </UiCard>
</template>
