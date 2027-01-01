<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight, CircleAlert } from '@lucide/vue'
import type { Schemas, CategoryRule, CategoryRuleMatch } from '@cashflut/api-client'
import { emptyRule, ruleInput, type RuleErrors, type RuleForm } from '~/utils/rule'

// Creates, changes or deletes a rule of one space in a side panel, and shows what saving it does.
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
const textOf = useErrorText()
const { shortDay, decimal } = useFormat()
const { options, label, name, mark } = useCategories()
const { saveRule, deleteRule, previewRule, reviewSorting } = useMutations(props.afterSave)
const { choices: targets, session } = useHouseholdEntries()

const formElement = useTemplateRef<HTMLFormElement>('formElement')
const directionHint = useId()
const target = ref('')
const form = reactive<RuleForm>({ ...emptyRule })
const errors = ref<RuleErrors>({})
const failure = ref<unknown>(null)
const advanced = ref(false)
const deleting = ref(false)

const advancedFields = ['counterparty_iban', 'merchant_category_code', 'priority'] as const
const populated = () => advancedFields.some((field) => form[field] !== emptyRule[field])

// A rule for a person only sorts contributions, so the choice shows with that category.
const contribution = computed(
  () => session.household?.id === props.spaceId && mark(form.category_id)?.key === 'contributions',
)
watch(contribution, (value) => {
  if (!value && mark(form.category_id)) target.value = ''
})

const checked = computed(() => {
  const result = ruleInput(form)
  if (target.value && form.counterparty_iban.trim() && !result.errors.counterparty_iban)
    result.errors.counterparty_iban = messageKey('rule.error.target')
  return result
})
const input = computed(() =>
  checked.value.input && Object.keys(checked.value.errors).length === 0
    ? { ...checked.value.input, ...contributionTarget(target.value) }
    : undefined,
)
const {
  preview,
  failure: previewFailure,
  loading,
  more,
  refresh,
} = useRulePreview(
  () => (open.value && input.value ? { ...input.value, rule_id: props.rule?.id ?? null } : undefined),
  (value) => previewRule.mutateAsync(value),
)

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
      direction: rule.direction ?? 'both',
    })
  }
  errors.value = {}
  failure.value = null
  deleting.value = false
  advanced.value = populated()
})

function show(found: RuleErrors) {
  errors.value = found
  if (advancedFields.some((field) => found[field])) advanced.value = true
}

// A mistake in a field shows after a pause, because a save that needs the preview cannot point at it.
// What is still empty only counts when the person saves.
let pause: ReturnType<typeof setTimeout> | undefined
watch(
  () => checked.value.errors,
  (found) => {
    clearTimeout(pause)
    const visible = errors.value
    errors.value = Object.fromEntries(
      Object.entries(found).filter(([field, text]) => visible[field as keyof RuleErrors] === text),
    )
    pause = setTimeout(
      () =>
        show({
          ...found,
          category_id: errors.value.category_id,
          conditions: errors.value.conditions,
        }),
      800,
    )
  },
)
onScopeDispose(() => clearTimeout(pause))

const choices = computed(() => [{ value: '', label: t('rule.field.choose') }, ...options(props.spaceId)])
/** The category without its main category, as the list of the rules names it. */
const shortName = (id: string | null) => {
  const category = mark(id)
  return category ? label(category) : name(id)
}
function origin({ transaction, changed }: CategoryRuleMatch) {
  const date = shortDay(transaction.booking_date)
  const category = shortName(transaction.category_id)
  return changed ? t('rule.preview.was', { date, category }) : `${date} · ${category}`
}

const saving = computed(
  () => saveRule.isLoading.value || reviewSorting.isLoading.value || deleteRule.isLoading.value,
)
const needsPreview = computed(() => !!props.requirePreview && !preview.value)
async function save() {
  clearTimeout(pause)
  show(checked.value.errors)
  failure.value = null
  const value = input.value
  if (!value) {
    await nextTick()
    formElement.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
    return
  }
  if (needsPreview.value || saving.value) return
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
          rule: value,
        },
      })
    } else await saveRule.mutateAsync({ id: props.rule?.id, rule: value })
    open.value = false
    notify.success(t('rule.saved'))
  } catch (error) {
    failure.value = error
    // The server refuses an approval whose preview is out of date.
    if (props.proposal) void refresh()
  }
}

async function remove() {
  if (!props.rule) return
  failure.value = null
  try {
    await deleteRule.mutateAsync(props.rule.id)
    open.value = false
    notify.success(t('rules.delete.done'))
  } catch (error) {
    failure.value = error
  }
}
</script>

<template>
  <CustomDetailPanel
    v-model:open="open"
    :title="rule ? t('rule.edit') : t('rule.create')"
    :description="t('rule.description')"
    :close-label="t('dialog.close')"
  >
    <template #mark><CategoryMark large :mark="mark(form.category_id) ?? {}" /></template>
    <form ref="formElement" novalidate class="grid min-w-0 gap-4" @submit.prevent="save">
      <SelectField
        v-model="form.category_id"
        :label="t('rule.field.category')"
        :options="choices"
        :error="errors.category_id"
      />
      <SelectField
        v-if="contribution"
        v-model="target"
        :options="[{ value: '', label: t('people.generic') }, ...targets]"
        :label="t('people.target')"
        :hint="t('people.rule')"
      />
      <RepaymentRule :space-id="spaceId" :recipient="form.counterparty" />
      <UiField>
        <UiFieldTitle>{{ t('rule.field.direction') }}</UiFieldTitle>
        <ChoiceGroup
          v-model="form.direction"
          fill
          :label="t('rule.field.direction')"
          :aria-describedby="directionHint"
          :options="[
            { value: 'both', label: t('rule.direction.both') },
            { value: 'cost', label: t('rule.direction.cost') },
            { value: 'income', label: t('rule.direction.income') },
          ]"
        />
        <UiFieldDescription :id="directionHint">{{ t('rule.field.directionHint') }}</UiFieldDescription>
      </UiField>
      <TextField
        v-model="form.counterparty"
        :label="t('rule.field.counterparty')"
        :placeholder="t('rule.field.any')"
        :maxlength="200"
      />
      <TextField
        v-model="form.purpose"
        :label="t('rule.field.purpose')"
        :placeholder="t('rule.field.any')"
        :maxlength="200"
      />
      <div class="grid grid-cols-2 items-start gap-3">
        <TextField
          v-model="form.amount_min"
          inputmode="decimal"
          :label="t('rule.field.amountMin')"
          :placeholder="t('rule.field.any')"
          :error="errors.amount_min"
          :maxlength="20"
        />
        <TextField
          v-model="form.amount_max"
          inputmode="decimal"
          :label="t('rule.field.amountMax')"
          :placeholder="t('rule.field.any')"
          :error="errors.amount_max"
          :maxlength="20"
        />
      </div>
      <UiCollapsible v-model:open="advanced" class="grid min-w-0 gap-4">
        <UiCollapsibleTrigger
          class="flex min-h-6 items-center gap-2 text-left text-sm font-semibold text-muted-foreground max-md:min-h-11 [&[data-state=open]>svg]:rotate-90"
        >
          <ChevronRight class="size-4 shrink-0" aria-hidden="true" />{{ t('rule.field.advanced') }}
        </UiCollapsibleTrigger>
        <UiCollapsibleContent class="grid min-w-0 gap-4">
          <TextField
            v-model="form.counterparty_iban"
            :label="t('rule.field.iban')"
            :placeholder="t('rule.field.any')"
            :error="errors.counterparty_iban"
            :maxlength="50"
          />
          <TextField
            v-model="form.merchant_category_code"
            inputmode="numeric"
            :label="t('rule.field.code')"
            :placeholder="t('rule.field.any')"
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
        </UiCollapsibleContent>
      </UiCollapsible>

      <!-- The height of three matches, so that the buttons stay in place while a preview loads. -->
      <section class="min-h-62 min-w-0 border-t pt-4" :aria-busy="loading">
        <div role="status" class="flex flex-wrap justify-between gap-x-3">
          <template v-if="preview">
            <p class="font-semibold">{{ t('rule.preview.matched', preview.matched) }}</p>
            <p :class="preview.changed ? 'text-primary' : 'text-muted-foreground'">
              {{ t('rule.preview.changed', preview.changed) }}
            </p>
          </template>
          <p v-else-if="loading" class="text-muted-foreground">{{ t('rule.preview.loading') }}</p>
          <p v-else-if="!previewFailure" class="text-sm text-muted-foreground">
            {{ t('rule.preview.incomplete') }}
          </p>
        </div>
        <UiAlert v-if="previewFailure" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>
            <p>{{ textOf(previewFailure) }}</p>
            <UiButton type="button" variant="outline" size="sm" class="mt-3 max-md:h-11" @click="refresh()">{{
              t('states.error.retry')
            }}</UiButton>
          </UiAlertDescription>
        </UiAlert>
        <ul v-if="preview?.items.length" :aria-label="t('rule.preview.list')" class="mt-3 divide-y">
          <li
            v-for="item in preview.items"
            :key="item.transaction.id"
            class="flex min-w-0 items-center gap-3 py-2.5"
          >
            <div class="min-w-0 flex-1 wrap-anywhere">
              <p class="font-semibold">{{ titleOf(item.transaction) }}</p>
              <p class="text-sm text-muted-foreground">{{ origin(item) }}</p>
            </div>
            <div class="max-w-1/2 text-right">
              <p>
                <SignedAmount
                  :amount="item.transaction.amount"
                  :currency="item.transaction.currency"
                  :transfer="item.transaction.own_transfer"
                />
              </p>
              <p
                class="text-sm wrap-anywhere"
                :class="item.changed ? 'text-primary' : 'text-muted-foreground'"
              >
                {{
                  item.changed
                    ? t('rule.preview.becomes', { category: shortName(item.new_category_id) })
                    : t('rule.preview.stays')
                }}
              </p>
            </div>
          </li>
        </ul>
        <UiButton
          v-if="preview?.next_cursor"
          type="button"
          variant="outline"
          size="sm"
          class="mt-2 max-md:h-11"
          :disabled="loading"
          @click="more()"
          >{{ t('rule.preview.more') }}</UiButton
        >
      </section>

      <UiAlert v-if="failure || errors.conditions" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertDescription>{{ failure ? textOf(failure) : t(errors.conditions!) }}</UiAlertDescription>
      </UiAlert>
      <div class="flex flex-wrap items-center justify-end gap-2.5">
        <UiButton
          v-if="rule"
          type="button"
          variant="ghost"
          class="mr-auto -ml-4 text-destructive hover:text-destructive max-md:h-11"
          :disabled="saving"
          @click="deleting = true"
          >{{ t('rules.delete.action') }}</UiButton
        >
        <UiButton type="button" variant="outline" class="max-md:h-11" @click="open = false">{{
          t('dialog.cancel')
        }}</UiButton>
        <UiButton type="submit" class="max-md:h-11" :disabled="saving || needsPreview">{{
          t('form.save')
        }}</UiButton>
      </div>
    </form>
    <ConfirmDialog
      v-model:open="deleting"
      :title="t('rules.delete.title', { name: rule ? name(rule.category_id) : '' })"
      :description="t('rules.delete.text')"
      :confirm-label="t('rules.delete.action')"
      @confirm="remove"
    />
  </CustomDetailPanel>
</template>
