<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CalendarDays, CircleAlert, SlidersHorizontal } from '@lucide/vue'
import type { Schemas } from '@cashflut/api-client'

// How the person counts: by calendar months or from salary to salary. It applies to the overview,
// the statistics and the budgets. The account below the buttons filters only the overview.
const props = defineProps<{
  data: Schemas['MoneyOverview']
  accounts: { value: string; label: string }[]
  account: string
}>()
const emit = defineEmits<{ account: [id: string] }>()
const { t, locale } = useI18n()
const localePath = useLocalePath()
const { money } = useFormat()
const { days } = usePeriodNames()
const notify = useNotify()
const textOf = useErrorText()
const { saveOverview } = useMutations()

const open = ref(false)
const kind = ref('month_end')
const salary = ref('')
const includeOpen = ref(true)
const failure = ref<unknown>()
const switchId = useId()

const salaries = computed(() => props.data.period_choices?.salaries ?? [])
const chosen = computed(() => salaries.value.find((item) => item.id === salary.value))

/** The panel starts from what is saved each time. Without a salary the first one is the suggestion. */
watch(
  open,
  (now) => {
    if (!now) return
    const saved = props.data.settings
    kind.value = saved.horizon
    salary.value =
      salaries.value.find((item) => item.id === saved.salary_income_id)?.id ?? salaries.value[0]?.id ?? ''
    includeOpen.value = saved.include_open ?? true
    failure.value = undefined
  },
  { immediate: true },
)

const shortDate = (value: string) =>
  new Intl.DateTimeFormat(locale.value, { day: 'numeric', month: 'numeric', timeZone: 'UTC' }).format(
    new Date(`${value}T00:00:00Z`),
  )
const kinds = computed(() => {
  const month = props.data.period_choices
  const item = chosen.value
  return [
    {
      value: 'month_end',
      label: t('period.month'),
      description: month ? days(month.from, month.to, 'long') : undefined,
    },
    {
      value: 'salary',
      label: t('period.salary'),
      description: !item
        ? t('period.noSalary')
        : item.from && item.to
          ? days(item.from, item.to, 'long')
          : t('period.noBooking'),
      disabled: salaries.value.length === 0,
    },
  ]
})
const salaryOptions = computed(() =>
  salaries.value.map((item) => ({
    value: item.id,
    label:
      item.amount && item.received_on
        ? t('period.last', {
            name: item.name,
            amount: money(item.amount, item.currency),
            date: shortDate(item.received_on),
          })
        : item.name,
  })),
)

async function save() {
  failure.value = undefined
  const bySalary = kind.value === 'salary' && salary.value
  try {
    await saveOverview.mutateAsync({
      horizon: bySalary ? 'salary' : 'month_end',
      salary_income_id: bySalary ? salary.value : undefined,
      include_open: includeOpen.value,
      // The accounts of the available money have their own page.
      choices: props.data.settings.choices,
    })
    open.value = false
    notify.success(t('overview.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <CustomDetailPanel
    v-model:open="open"
    :title="t('period.title')"
    :description="t('period.description')"
    :close-label="t('dialog.close')"
  >
    <template #trigger>
      <UiButton
        variant="ghost"
        size="icon"
        class="-my-2 -mr-2 shrink-0 text-muted-foreground max-md:-my-3 max-md:size-11"
        :aria-label="t('period.title')"
        ><SlidersHorizontal aria-hidden="true"
      /></UiButton>
    </template>
    <form class="grid gap-5" @submit.prevent="save">
      <CustomChoiceTiles
        v-model="kind"
        :choices="kinds"
        :label="t('period.title')"
        :disabled="saveOverview.isLoading.value"
        class="[&_legend]:sr-only [&>div]:grid-cols-1! [&_label]:items-center [&_input]:mt-0 [&_input]:size-5 [&_input]:appearance-none [&_input]:rounded-full [&_input]:border-2 [&_input]:border-muted-foreground [&_input:checked]:border-5 [&_input:checked]:border-primary [&_label:has(:checked)]:bg-primary/10 [&_label]:rounded-lg"
      >
        <template #mark="{ value }">
          <CategoryMark v-if="value === 'salary'" large :mark="{ icon: 'banknote', color: 'green' }" />
          <span
            v-else
            aria-hidden="true"
            class="inline-flex size-9 shrink-0 items-center justify-center rounded-[9px] bg-(--category-blue-background) text-(--category-blue)"
            ><CalendarDays class="size-[18px]"
          /></span>
        </template>
        <template #actions="{ value }">
          <NuxtLink
            v-if="value === 'salary' && !salaries.length"
            class="text-sm underline underline-offset-4"
            :to="localePath('/contracts')"
            >{{ t('period.addSalary') }}</NuxtLink
          >
        </template>
      </CustomChoiceTiles>
      <SelectField
        v-if="kind === 'salary' && salaries.length"
        v-model="salary"
        class="[&_select]:pr-7 [&_select]:text-ellipsis"
        :label="t('period.yourSalary')"
        :options="salaryOptions"
      />
      <CustomSettingsRow>
        <label :for="switchId" class="block font-semibold">{{ t('period.includeOpen') }}</label>
        <p :id="`${switchId}-hint`" class="text-sm text-muted-foreground">
          {{ t('period.includeOpenHint') }}
        </p>
        <template #control>
          <UiSwitch :id="switchId" v-model="includeOpen" :aria-describedby="`${switchId}-hint`" />
        </template>
      </CustomSettingsRow>
      <UiAlert v-if="failure" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ textOf(failure) }}</UiAlertDescription>
      </UiAlert>
      <div class="flex flex-wrap gap-2.5">
        <UiButton type="submit" class="max-md:h-11" :disabled="saveOverview.isLoading.value">{{
          t('form.save')
        }}</UiButton>
        <UiButton type="button" variant="outline" class="max-md:h-11" @click="open = false">{{
          t('dialog.cancel')
        }}</UiButton>
      </div>
    </form>
    <div class="grid gap-4 border-t pt-5">
      <SelectField
        :model-value="account"
        :options="accounts"
        :label="t('transactions.filter.account')"
        :hint="t('period.accountHint')"
        @update:model-value="emit('account', $event)"
      />
      <p>
        <NuxtLink
          class="inline-flex min-h-6 items-center text-sm underline underline-offset-4 max-md:min-h-11"
          :to="localePath('/available')"
          >{{ t('overview.available') }}</NuxtLink
        >
      </p>
    </div>
  </CustomDetailPanel>
</template>
