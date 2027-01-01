<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import type { Household, Schemas } from '@cashflut/api-client'

const props = defineProps<{ household: Household }>()
type Entry = Schemas['HouseholdPerson']
const { t, locale } = useI18n()
const entryPrefix = 'person:'
const { money, percent, signedMoney } = useFormat()
const notify = useNotify()
const { add, edit, remove, picture, choices } = useHouseholdEntries()
const accounts = useAccountsQuery()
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
      split: lines.every((r) => r.share) ? lines.map((r) => percent(r.share!)).join(' / ') : '',
    }
  })
})
const selected = ref<Entry>()
const open = ref(false)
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
  removing.value = drop
  name.value = p?.name ?? ''
  numbers.value = p?.ibans.join(', ') ?? ''
  color.value = p?.color ?? ''
  replacements.value = {}
  failure.value = null
  open.value = true
}
async function save() {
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
    <UiCardContent class="flex flex-col gap-4"
      ><Teleport to="#household-management"
        ><details class="relative">
          <summary
            class="flex justify-between gap-2 items-center h-9 cursor-pointer rounded-lg border px-3 py-2 text-sm font-medium max-md:h-11"
          >
            {{ t('reports.more') }}<ChevronDown class="size-4" />
          </summary>
          <div
            class="absolute top-full left-0 z-20 mt-2 grid max-h-[65vh] w-72 gap-4 overflow-auto rounded-xl border bg-card p-4 shadow-lg md:right-0 md:left-auto"
          >
            <h2 class="font-semibold">{{ t('people.title') }}</h2>
            <p>{{ t('people.hint') }}</p>
            <div v-for="p in household.people" :key="p.id" class="flex flex-col gap-2 border-b pb-3">
              <div class="flex flex-wrap items-center gap-2">
                <img
                  v-if="p.picture_id"
                  class="size-10 rounded-full object-cover"
                  alt=""
                  :src="'/v1/household-person-pictures/' + p.picture_id + '/content'"
                />
                <span
                  v-if="p.color"
                  :class="
                    { green: 'bg-primary', red: 'bg-destructive', blue: 'bg-chart-2', orange: 'bg-chart-3' }[
                      p.color
                    ]
                  "
                  class="size-3 rounded-full"
                  :title="colorNames[p.color]"
                />
                <strong class="break-all">{{ p.name }}</strong>
                <UiButton variant="outline" @click="start(p)">{{ t('people.edit') }}</UiButton>
                <UiButton variant="outline" @click="start(p, true)">{{ t('people.remove') }}</UiButton>
              </div>
              <p v-if="p.ibans.length" class="break-all">{{ p.ibans.join(', ') }}</p>
              <FileField
                v-if="storage.data.value?.state === 'ready'"
                :label="t('account.logo.picture.add')"
                :hint="t('people.picture')"
                :accept="pictureTypes"
                :required="false"
                @select="(file) => file && changePicture(p.id, file)"
              />
              <UiButton v-if="p.picture_id" variant="outline" @click="askPicture(p)">{{
                t('account.logo.picture.remove')
              }}</UiButton>
            </div>
            <UiButton class="self-start" @click="start()">{{ t('people.add') }}</UiButton>
            <slot name="management" />
          </div></details
      ></Teleport>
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
      <UiSkeleton v-if="comparison.isLoading.value" class="h-16" />
      <UiButton v-else-if="comparison.error.value" @click="comparison.refetch()">{{
        t('states.error.retry')
      }}</UiButton>
      <p v-else-if="!comparisons.length">{{ t('people.empty') }}</p>
      <ExcludedBookings :count="comparison.data.value?.[0]?.excluded_bookings" />
      <template v-for="{ currency, lines, first, settlement, split } in comparisons" :key="currency">
        <dl class="flex flex-col gap-2 tabular-nums">
          <div v-if="first.shared_cost" class="flex flex-col-reverse">
            <dt class="text-sm text-muted-foreground">{{ t('reports.sharedCosts') }} {{ split }}</dt>
            <dd class="text-3xl font-semibold">{{ money(first.shared_cost, currency) }}</dd>
          </div>
          <div
            v-for="line in lines"
            :key="line.user_id ?? line.person_id"
            class="relative grid gap-1 pt-2"
            :class="{ 'pl-12': line.name }"
          >
            <dt class="flex min-h-6 items-center gap-2 font-medium">
              <CustomMark
                v-if="line.name"
                class="absolute top-[calc(50%+0.25rem)] left-0 -translate-y-1/2 rounded-full!"
                :tone="line.tone"
                :color-key="line.user_id ?? entryPrefix + line.person_id"
                :initials="line.name.slice(0, 1)"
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
          <div v-else-if="first.balance" class="mt-2 border-t pt-3">
            <dt>{{ t('reports.overallDifference', { balance: signedMoney(first.balance, currency) }) }}</dt>
            <dd />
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
    <FormDialog
      v-model:open="open"
      :title="removing ? t('people.removeName', { name }) : selected ? t('people.edit') : t('people.add')"
      :description="removing ? t('people.loss') : t('people.hint')"
      :submit-label="removing ? t('people.remove') : t('form.save')"
      :destructive="removing"
      :busy="
        add.isLoading.value ||
        edit.isLoading.value ||
        remove.isLoading.value ||
        (removing && !accounts.data.value)
      "
      :failure="failure"
      @submit="save"
    >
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
        <TextField v-model="name" :label="t('people.name')" :maxlength="100" required />
        <template v-if="selected">
          <TextField v-model="numbers" :label="t('people.numbers')" :hint="t('people.numberHint')" />
          <SelectField
            v-model="color"
            :label="t('people.color')"
            :options="[
              { value: '', label: t('people.none') },
              ...colors.map((c) => ({ value: c, label: colorNames[c] })),
            ]"
          />
        </template>
      </template>
      <p v-if="selected" class="text-sm">{{ t('people.privacy') }}</p>
    </FormDialog>
    <ConfirmDialog
      v-model:open="confirm"
      :title="t('account.logo.picture.confirmTitle')"
      :description="t('people.deletePicture')"
      :confirm-label="t('account.logo.picture.remove')"
      @confirm="deleting && changePicture(deleting.id)"
    />
  </UiCard>
</template>
