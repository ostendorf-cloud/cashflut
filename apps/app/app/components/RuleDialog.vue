<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas, CategoryRule, CategoryRulePreview } from '@cashflut/api-client'
import { emptyRule, ruleInput, type RuleErrors, type RuleForm } from '~/utils/rule'

// Creates or changes a rule of one space, with a preview of what saving it does.
const props = defineProps<{
  afterSave?: () => Promise<void>
  spaceId: string
  rule?: CategoryRule | null
  draft?: Partial<RuleForm>
  requirePreview?: boolean
  proposal?: Schemas['SortingGroup']
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const { titleOf } = useTitle()
const notify = useNotify()
const { day, decimal } = useFormat()
const { options, name } = useCategories()
const { saveRule, previewRule, reviewSorting } = useMutations(props.afterSave)

const target = ref('')
const { choices: targets, session } = useHouseholdEntries()
const form = reactive<RuleForm>({ ...emptyRule })
const errors = ref<RuleErrors>({})
const failure = ref<unknown>(null)
const preview = ref<CategoryRulePreview | null>(null)
// The input the preview shows.
const previewed = ref('')

watch(open, (value) => {
  if (!value) return
  const rule = props.rule
  target.value = rule?.user_id ?? (rule?.person_id ? 'person:' + rule.person_id : '')
  Object.assign(form, emptyRule, props.draft)
  if (rule) {
    Object.assign(form, {
      category_id: rule.category_id,
      priority: String(rule.priority),
      counterparty: rule.counterparty ?? '',
      counterparty_iban: rule.counterparty_iban ?? '',
      purpose: rule.purpose ?? '',
      amount_min: rule.amount_min ? decimal(rule.amount_min) : '',
      amount_max: rule.amount_max ? decimal(rule.amount_max) : '',
      merchant_category_code: rule.merchant_category_code ?? '',
    })
  }
  errors.value = {}
  failure.value = null
  preview.value = null
})

const choices = computed(() => [{ value: '', label: t('rule.field.choose') }, ...options(props.spaceId)])
const outdated = computed(
  () => JSON.stringify({ ...ruleInput(form).input, ...contributionTarget(target.value) }) !== previewed.value,
)

function check() {
  const result = ruleInput(form)
  errors.value = result.errors
  failure.value = null
  return result.input ? { ...result.input, ...contributionTarget(target.value) } : undefined
}

async function show(more = false) {
  const input = check()
  if (!input) return
  try {
    const previous = more ? preview.value : null
    const result = await previewRule.mutateAsync({
      ...input,
      rule_id: props.rule?.id ?? null,
      cursor: previous?.next_cursor,
    })
    if (previous && previous.version !== result.version) {
      preview.value = null
      notify.failure(new Error(t('rule.preview.outdated')))
      return
    }
    preview.value = previous ? { ...result, items: [...previous.items, ...result.items] } : result
    previewed.value = JSON.stringify(input)
  } catch (error) {
    preview.value = null
    failure.value = error
  }
}

const needsPreview = computed(
  () => props.requirePreview && (!preview.value || outdated.value || previewRule.isLoading.value),
)
async function save() {
  if (needsPreview.value) return
  const input = check()
  if (!input) return
  try {
    if (props.proposal) {
      if (!preview.value?.version) return
      await reviewSorting.mutateAsync({
        id: props.spaceId,
        action: {
          action: 'approve',
          id: props.proposal.id,
          version: props.proposal.version,
          preview_version: preview.value.version,
          rule: input,
        },
      })
    } else await saveRule.mutateAsync({ id: props.rule?.id, rule: input })
    open.value = false
    notify.success(t('rule.saved'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <FormDialog
    v-model:open="open"
    :title="rule ? t('rule.edit') : t('rule.create')"
    :description="requirePreview ? t('starter.description') : t('rule.description')"
    :submit-label="t('rule.save')"
    :busy="saveRule.isLoading.value || reviewSorting.isLoading.value || needsPreview"
    :failure="failure"
    @submit="save"
  >
    <UiAlert v-if="errors.conditions" variant="destructive" role="alert">
      <UiAlertDescription>{{ t(errors.conditions) }}</UiAlertDescription>
    </UiAlert>
    <SelectField
      v-if="session.household?.id === spaceId"
      v-model="target"
      :options="[{ value: '', label: t('people.generic') }, ...targets]"
      :label="t('people.target')"
      :hint="t('people.rule')"
    />
    <SelectField
      v-model="form.category_id"
      :label="t('rule.field.category')"
      :options="choices"
      :error="errors.category_id"
    />
    <TextField v-model="form.counterparty" :label="t('rule.field.counterparty')" :maxlength="200" />
    <RepaymentRule :space-id="spaceId" :recipient="form.counterparty" />
    <TextField
      v-model="form.counterparty_iban"
      :label="t('rule.field.iban')"
      :error="errors.counterparty_iban"
      :maxlength="50"
    />
    <TextField v-model="form.purpose" :label="t('rule.field.purpose')" :maxlength="200" />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField
        v-model="form.amount_min"
        inputmode="decimal"
        :label="t('rule.field.amountMin')"
        :error="errors.amount_min"
        :hint="t('rule.field.amountHint')"
        :maxlength="20"
      />
      <TextField
        v-model="form.amount_max"
        inputmode="decimal"
        :label="t('rule.field.amountMax')"
        :error="errors.amount_max"
        :maxlength="20"
      />
    </div>
    <TextField
      v-model="form.merchant_category_code"
      inputmode="numeric"
      :label="t('rule.field.code')"
      :hint="t('rule.field.codeHint')"
      :error="errors.merchant_category_code"
      :maxlength="4"
    />
    <TextField
      v-model="form.priority"
      inputmode="numeric"
      :label="t('rule.field.priority')"
      :hint="t('rule.field.priorityHint')"
      :error="errors.priority"
      :maxlength="4"
      required
    />

    <div class="flex flex-col gap-3">
      <div>
        <UiButton
          type="button"
          variant="outline"
          class="max-md:h-11"
          :disabled="previewRule.isLoading.value"
          @click="show()"
        >
          {{ t('rule.preview.action') }}
        </UiButton>
      </div>
      <div role="status" class="text-sm">
        <template v-if="preview">
          <p v-if="outdated" class="font-medium">{{ t('rule.preview.outdated') }}</p>
          <p>{{ t('rule.preview.matched', preview.matched) }}</p>
          <p>{{ t('rule.preview.changed', preview.changed) }}</p>
        </template>
      </div>
      <ul
        v-if="preview && preview.items.length > 0"
        tabindex="0"
        :aria-label="t('rule.preview.list')"
        class="max-h-60 divide-y overflow-y-auto rounded-md border text-sm"
      >
        <li v-for="item in preview.items" :key="item.transaction.id" class="flex flex-col gap-0.5 p-3">
          <p class="flex flex-wrap justify-between gap-x-3">
            <span class="min-w-0 font-medium break-words">
              {{ titleOf(item.transaction) }}
            </span>
            <span class="tabular-nums">
              <SignedAmount
                :amount="item.transaction.amount"
                :currency="item.transaction.currency"
                :transfer="item.transaction.own_transfer"
              />
            </span>
          </p>
          <p class="text-muted-foreground">
            {{ day(item.transaction.booking_date) }} · {{ name(item.transaction.category_id) }} ·
            <span v-if="item.transaction.category_source === 'ai'">{{ t('categorySource.ai') }}</span>
            {{ item.changed ? t('rule.preview.changes') : t('rule.preview.stays') }}
          </p>
        </li>
      </ul>
      <UiButton
        v-if="preview?.next_cursor"
        type="button"
        class="min-h-11"
        :disabled="outdated || previewRule.isLoading.value"
        @click="show(true)"
        >{{ t('sorting.next') }}</UiButton
      >
    </div>
  </FormDialog>
</template>
