<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, Household, Schemas } from '@cashflut/api-client'

const props = defineProps<{ household: Household; accounts: Account[]; accountId?: string }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { percent } = useFormat()
const notify = useNotify()
const errorText = useErrorText()
const { updateShares } = useMutations()
const failure = ref<unknown>()
const common = ref(false)
const selected = ref('')
type Inputs = Record<string, string>
const originals = ref<Record<string, Inputs>>({})
const individual = ref<Record<string, Inputs>>({})
const together = ref<Inputs>({})
const people = computed(() => [
  ...props.household.members.map((m) => ({ id: m.user_id, name: m.name || m.email })),
  ...(props.household.people ?? []).map((p) => ({ id: 'person:' + p.id, name: p.name })),
])
function initial(a: Account): Inputs {
  const shares = new Map([
    ...a.shares.map((s) => [s.user_id, s.percent] as const),
    ...(a.person_shares ?? []).map((s) => ['person:' + s.person_id, s.percent] as const),
  ])
  return Object.fromEntries(
    people.value.map((p) => [p.id, percentString(parsePercent(shares.get(p.id) ?? '0') ?? 0)]),
  )
}
watch(open, (value) => {
  if (!value) return
  failure.value = undefined
  selected.value = props.accountId ?? props.accounts[0]?.id ?? ''
  const entries = props.accounts.map((a) => [a.id, initial(a)] as const)
  originals.value = Object.fromEntries(entries)
  individual.value = Object.fromEntries(entries.map(([id, inputs]) => [id, { ...inputs }]))
  together.value = { ...originals.value[selected.value] }
  common.value = !props.accountId && entries.every(([, inputs]) => sameSplit(inputs, together.value))
})
const inputs = computed(() => (common.value ? together.value : (individual.value[selected.value] ?? {})))
const check = computed(() => checkShares(inputs.value))
const total = computed(() => percent(percentString(check.value.total)))
const affected = computed(() =>
  props.accounts.filter(
    (a) => common.value || !sameSplit(individual.value[a.id] ?? {}, originals.value[a.id] ?? {}),
  ),
)
const changes = computed(() => {
  const accounts: Schemas['AccountSplit'][] = []
  for (const a of affected.value) {
    const values = common.value ? together.value : individual.value[a.id]
    if (!values || people.value.some((p) => !(p.id in values)) || !originals.value[a.id]) return null
    const split = completeSplit(values)
    if (!split) return null
    accounts.push({ account_id: a.id, ...split })
  }
  return accounts.length ? accounts : null
})
async function save() {
  if (!changes.value || updateShares.isLoading.value) return
  failure.value = undefined
  try {
    await updateShares.mutateAsync({ id: props.household.id, accounts: changes.value })
    open.value = false
    notify.success(t('account.shares.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>
<template>
  <CustomDetailPanel
    v-model:open="open"
    :title="t('account.shares.action')"
    :description="t('account.shares.description')"
    :close-label="t('dialog.close')"
  >
    <form class="grid gap-4" @submit.prevent="save">
      <fieldset :disabled="updateShares.isLoading.value" class="grid min-w-0 gap-4">
        <div class="flex flex-wrap gap-1">
          <UiButton
            v-for="mode in [true, false]"
            :key="String(mode)"
            type="button"
            :aria-pressed="common === mode"
            :variant="common === mode ? 'secondary' : 'ghost'"
            @click="common = mode"
            >{{ mode ? t('account.shares.common') : t('account.shares.individual') }}</UiButton
          >
        </div>
        <SelectField
          v-if="!common"
          v-model="selected"
          :label="t('recurring.account')"
          :options="accounts.map((a) => ({ value: a.id, label: a.name }))"
        />
        <div v-for="p in people" :key="p.id" class="flex items-center gap-2 border-b pb-3">
          <HouseholdMark
            :identity="p.id.replace('person:', '')"
            :name="p.name"
            :person="household.people?.find((person) => 'person:' + person.id === p.id)"
          />
          <label class="min-w-0 basis-1/5 wrap-anywhere" :for="'split-' + p.id">{{ p.name }}</label>
          <input
            type="range"
            min="0"
            max="10000"
            step="1"
            class="min-w-0 flex-1 accent-primary"
            :aria-label="p.name"
            :aria-valuetext="percent(percentString(parsePercent(inputs[p.id] ?? '') ?? 0))"
            :value="parsePercent(inputs[p.id] ?? '') ?? 0"
            @input="inputs[p.id] = percentString(($event.target as HTMLInputElement).valueAsNumber)"
          />
          <UiInput
            :id="'split-' + p.id"
            v-model="inputs[p.id]"
            :aria-label="t('account.shares.field', { name: p.name })"
            class="w-20 max-w-[25%] text-right"
            inputmode="decimal"
            :maxlength="6"
            :aria-invalid="check.invalid.includes(p.id)"
          />
          %
        </div>
        <p v-if="check.invalid.length" role="alert">{{ t('account.shares.invalid') }}</p>
        <div class="grid justify-items-start gap-4">
          <p
            role="status"
            class="flex w-full justify-between font-semibold"
            :class="check.total !== whole ? 'text-destructive' : ''"
          >
            <template v-if="check.exceeds">{{ t('account.shares.exceeds', { total }) }}</template>
            <template v-else
              >{{ t('account.shares.total') }} <span>{{ total }}</span></template
            >
          </p>
          <UiButton
            type="button"
            variant="outline"
            @click="Object.assign(inputs, equalShares(people.map((p) => p.id)))"
            >{{ t('account.shares.equal') }}</UiButton
          >
        </div>
        <section v-if="affected.length" class="grid gap-2">
          <h3 class="font-semibold">{{ t('account.shares.affects') }}</h3>
          <div v-for="a in affected" :key="a.id" class="flex items-center gap-3">
            <CustomMark :color-key="a.id" :initials="a.name.slice(0, 2)" /><span
              class="min-w-0 flex-1 wrap-anywhere"
              >{{ a.name }}</span
            >
            <span class="max-w-1/2 wrap-anywhere">{{
              Object.values(common ? together : (individual[a.id] ?? {}))
                .map((v) => v || '0')
                .join(' / ')
            }}</span>
          </div>
        </section>
      </fieldset>
      <p v-if="failure" role="alert">{{ errorText(failure) }}</p>
      <div class="grid grid-cols-2 gap-2 [&_button]:h-auto [&_button]:min-h-11 [&_button]:whitespace-normal">
        <UiButton type="button" variant="outline" @click="open = false">{{
          t('dialog.cancel')
        }}</UiButton><UiButton type="submit" :disabled="!changes || updateShares.isLoading.value">{{
          t('account.shares.save')
        }}</UiButton>
      </div>
    </form>
  </CustomDetailPanel>
</template>
