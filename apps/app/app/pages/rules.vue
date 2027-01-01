<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight, Search } from '@lucide/vue'
import type { CategoryRule } from '@cashflut/api-client'
import { inDirection, ruleConditions, searchHit, type RuleDirection } from '~/utils/rule'

const { t, loadLocaleMessages, locale } = useI18n()
const languages = ['en-US', 'de-DE'] as const
const loaded = ref(false)
onMounted(async () => {
  await loadLocaleMessages(locale.value === 'en-US' ? 'de-DE' : 'en-US')
  loaded.value = true
})
function names(key: string) {
  return loaded.value ? languages.map((lang) => t(key, {}, { locale: lang })) : []
}
const route = useRoute()
const router = useRouter()
const { name, label, mark, inSpace } = useCategories()
const starter = ref<ReturnType<typeof starterRules>[number]>()
const { spaceId, options: spaces } = useSpaceChoice()
const examples = computed(() => starterRules(inSpace(spaceId.value), t, names))
useHead({ title: () => t('rules.title') })

const query = useRulesQuery()
const rules = computed(() =>
  (query.data.value?.items ?? [])
    .filter((rule) => rule.space_id === spaceId.value)
    .map((rule) => {
      const category = mark(rule.category_id)
      const conditions = ruleConditions(rule, locale.value, t)
      const direction = rule.direction === 'cost' || rule.direction === 'income' ? rule.direction : undefined
      return { rule, title: category ? label(category) : name(rule.category_id), conditions, direction }
    }),
)
const status = computed(() => pickViewStatus(query.status.value, rules.value.length))

// The direction is in the address. The search is not: it can hold a name or an IBAN.
const search = ref('')
const filters = ['both', 'cost', 'income'] as const satisfies readonly RuleDirection[]
const direction = computed({
  get: () => filters.find((value) => value === route.query.direction) ?? 'both',
  set: (value: RuleDirection) =>
    void router.replace({ query: { ...route.query, direction: value === 'both' ? undefined : value } }),
})
const found = computed(() =>
  rules.value.filter(({ rule, conditions, direction: own }) =>
    searchHit(
      [
        name(rule.category_id),
        rule.counterparty,
        rule.counterparty_iban,
        own && t(`rules.condition.${own}`),
        ...conditions,
      ],
      search.value,
      locale.value,
    ),
  ),
)
const tabs = computed(() =>
  filters.map((value) => ({
    value,
    label: t(`rules.filter.${value}`, {
      count: found.value.filter(({ rule }) => inDirection(rule, value)).length,
    }),
  })),
)
const visible = computed(() => found.value.filter(({ rule }) => inDirection(rule, direction.value)))
function showAll() {
  search.value = ''
  direction.value = 'both'
}

const editOpen = ref(false)
const editing = ref<CategoryRule | null>(null)
function edit(rule: CategoryRule | null, example?: typeof starter.value) {
  starter.value = example
  editing.value = rule
  editOpen.value = true
}
watch(spaceId, () => {
  editOpen.value = false
  search.value = ''
})
</script>

<template>
  <ViewFrame
    :title="t('rules.title')"
    :description="t('rules.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('rules.empty.title')"
    :empty-text="t('rules.empty.text')"
    @retry="query.refetch()"
  >
    <template #actions>
      <SelectField
        v-if="spaces.length > 1"
        v-model="spaceId"
        class="w-auto max-w-full [&_label]:sr-only"
        :label="t('categories.space')"
        :options="spaces"
      />
      <UiButton v-if="status === 'content'" class="max-md:h-11" @click="edit(null)">
        {{ t('rule.create') }}
      </UiButton>
    </template>
    <template v-if="status === 'content'" #filters>
      <div role="search" :aria-label="t('rules.title')" class="flex flex-wrap items-center gap-2.5">
        <label class="relative min-w-0 max-w-[520px] flex-1 basis-60"
          ><Search
            aria-hidden="true"
            class="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" /><UiInput
            v-model="search"
            class="pl-9 max-md:h-11"
            type="search"
            autocomplete="off"
            :aria-label="t('rules.search')"
            :placeholder="t('rules.search')"
            :maxlength="200"
        /></label>
        <ChoiceGroup v-model="direction" :label="t('rules.filter.label')" :options="tabs" />
      </div>
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="edit(null)">{{ t('rule.create') }}</UiButton>
    </template>

    <ol v-if="visible.length" class="divide-y overflow-hidden rounded-xl border bg-card">
      <li v-for="{ rule, title, conditions, direction: own } in visible" :key="rule.id">
        <h2>
          <button
            type="button"
            class="grid w-full grid-cols-[2.25rem_minmax(0,1fr)_1.125rem] items-center gap-x-3.5 gap-y-2 px-4 py-3 text-left outline-none hover:bg-accent focus-visible:ring-3 focus-visible:ring-ring focus-visible:ring-inset lg:grid-cols-[2.25rem_minmax(10.625rem,1fr)_minmax(0,3fr)_1.125rem]"
            :class="editOpen && editing?.id === rule.id && 'bg-accent'"
            @click="edit(rule)"
          >
            <CategoryMark large :mark="mark(rule.category_id) ?? {}" />
            <span class="min-w-0 font-semibold wrap-anywhere">{{ title }}</span>
            <span class="flex min-w-0 flex-wrap gap-2 max-lg:col-start-2 max-lg:row-start-2">
              <UiBadge
                v-if="own"
                variant="outline"
                class="px-2.5 py-1"
                :class="
                  own === 'cost'
                    ? 'border-(--payment-out)/40 text-(--payment-out)'
                    : 'border-(--payment-in)/40 text-(--payment-in)'
                "
                >{{ t(`rules.condition.${own}`) }}</UiBadge
              >
              <UiBadge
                v-for="condition in conditions"
                :key="condition"
                variant="outline"
                class="min-w-0 px-2.5 py-1 shrink text-left wrap-anywhere whitespace-normal"
                >{{ condition }}</UiBadge
              >
            </span>
            <ChevronRight
              class="size-4 justify-self-end text-muted-foreground max-lg:col-start-3 max-lg:row-start-1"
              aria-hidden="true"
            />
          </button>
        </h2>
      </li>
    </ol>
    <UiEmpty v-else class="border border-dashed" role="status">
      <UiEmptyHeader>
        <UiEmptyTitle>{{ t('rules.noMatch.title') }}</UiEmptyTitle>
        <UiEmptyDescription>{{ t('rules.noMatch.text') }}</UiEmptyDescription>
      </UiEmptyHeader>
      <UiEmptyContent>
        <UiButton variant="outline" class="max-md:h-11" @click="showAll">{{
          t('rules.noMatch.reset')
        }}</UiButton>
      </UiEmptyContent>
    </UiEmpty>

    <template v-if="examples.length" #below>
      <UiCollapsible>
        <UiCollapsibleTrigger
          class="flex min-h-6 items-center gap-2 px-0.5 text-left font-semibold text-muted-foreground max-md:min-h-11 [&[data-state=open]>svg]:rotate-90"
        >
          <ChevronRight class="size-4 shrink-0" aria-hidden="true" />{{ t('starter.title', examples.length) }}
        </UiCollapsibleTrigger>
        <UiCollapsibleContent class="grid gap-3 pt-3">
          <p class="max-w-2xl text-sm text-muted-foreground">{{ t('starter.description') }}</p>
          <ul class="max-w-[45rem] divide-y rounded-xl border bg-card px-4">
            <li
              v-for="example in examples"
              :key="example.category_id"
              class="flex flex-wrap items-center justify-between gap-2 py-3"
            >
              <div class="flex min-w-0 items-center gap-3.5 wrap-anywhere">
                <CategoryMark large :mark="mark(example.category_id)" />
                <div class="min-w-0">
                  <h2 class="font-semibold">{{ name(example.category_id) }}</h2>
                  <p class="text-sm text-muted-foreground">
                    {{
                      example.counterparty
                        ? t('rules.condition.counterparty', { value: example.counterparty })
                        : t('rules.condition.purpose', { value: example.purpose })
                    }}
                  </p>
                </div>
              </div>
              <UiButton variant="outline" class="max-md:h-11" @click="edit(null, example)"
                >{{ t('starter.open') }}<span class="sr-only">{{ name(example.category_id) }}</span></UiButton
              >
            </li>
          </ul>
        </UiCollapsibleContent>
      </UiCollapsible>
    </template>
    <template #dialogs>
      <RuleDialog
        v-model:open="editOpen"
        :space-id="spaceId"
        :rule="editing"
        :draft="starter"
        :require-preview="!!starter"
      />
    </template>
  </ViewFrame>
</template>
