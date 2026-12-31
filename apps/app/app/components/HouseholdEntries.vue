<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronDown } from '@lucide/vue'
import type { Household, Schemas } from '@cashflut/api-client'

const props = defineProps<{ household: Household }>()
type Entry = Schemas['HouseholdPerson']
const { t } = useI18n()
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
      <div class="flex items-center justify-between gap-2 [&_h2]:min-w-0">
        <h2 class="font-semibold">{{ t('people.comparison') }}</h2>
        <TextField
          v-model="month"
          class="min-w-0 max-w-[55%] basis-44 [&_label]:sr-only [&_input]:text-xs"
          type="month"
          :label="t('people.month')"
        />
      </div>
      <UiSkeleton v-if="comparison.isLoading.value" class="h-16" />
      <UiButton v-else-if="comparison.error.value" @click="comparison.refetch()">{{
        t('states.error.retry')
      }}</UiButton>
      <p v-else-if="!comparison.data.value?.length">{{ t('people.empty') }}</p>
      <dl v-else class="flex flex-col gap-2 tabular-nums">
        <template
          v-for="(line, index) in comparisonRows"
          :key="line.currency + (line.user_id ?? line.person_id)"
        >
          <template
            v-if="
              line.shared_cost && line.balance && comparison.data.value[index - 1]?.currency !== line.currency
            "
          >
            <dt class="text-sm text-muted-foreground">{{ t('reports.sharedCosts') }}</dt>
            <dd class="text-[26px] font-semibold">{{ money(line.shared_cost, line.currency) }}</dd>
            <dd class="text-sm text-muted-foreground">
              {{ t('reports.overallDifference', { balance: signedMoney(line.balance, line.currency) }) }}
            </dd>
            <dd v-if="line.total_shared_cost && line.total_balance" class="text-sm text-muted-foreground">
              <details>
                <summary class="cursor-pointer">{{ t('reports.lifetime') }}</summary>
                {{
                  t('reports.total', {
                    cost: money(line.total_shared_cost, line.currency),
                    balance: signedMoney(line.total_balance, line.currency),
                  })
                }}
              </details>
            </dd></template
          >
          <dt class="flex flex-wrap items-center gap-2 border-t pt-3 font-medium">
            <CustomMark
              v-if="line.name"
              class="rounded-full!"
              :tone="line.tone"
              :color-key="line.user_id ?? entryPrefix + line.person_id"
              :initials="line.name.slice(0, 1)"
            />
            {{ line.name }} <span v-if="line.share"> · {{ percent(line.share) }}</span>
            <span class="ml-auto text-right text-sm max-md:basis-full">
              {{
                t('people.figures', {
                  paid: money(line.paid, line.currency),
                  cost: money(line.cost, line.currency),
                })
              }}
              <strong v-if="line.difference">
                · {{ t('reports.difference') }} {{ signedMoney(line.difference, line.currency) }}</strong
              >
            </span>
          </dt>
          <dd v-if="line.length > 0"><StatisticsBar :tone="line.tone" :length="line.length" /></dd>
          <dd class="text-sm text-muted-foreground">
            <details>
              <summary class="cursor-pointer">{{ t('reports.lifetime') }}</summary>
              {{
                t('people.all', {
                  paid: money(line.total_paid, line.currency),
                  cost: money(line.total_cost, line.currency),
                })
              }}
              <span v-if="line.total_difference">
                · {{ t('reports.difference') }} {{ signedMoney(line.total_difference, line.currency) }}</span
              >
            </details>
          </dd></template
        >
      </dl>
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
