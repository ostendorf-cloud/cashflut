<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ChevronRight } from '@lucide/vue'
import type { Category, Schemas } from '@cashflut/api-client'

const { t } = useI18n()
const notify = useNotify()
const { query, items, label, path, inSpace, options } = useCategories()
const { spaceId, options: spaces } = useSpaceChoice()
const { createCategory, renameCategory, deleteCategory } = useMutations()
useHead({ title: () => t('categories.title') })

const tree = computed(() => categoryTree(inSpace(spaceId.value)))
const status = computed(() => pickViewStatus(query.status.value, tree.value.length))

const { count } = useFormat()
const textOf = useErrorText()
const icon = ref<Schemas['CategoryIcon']>()
const color = ref<Schemas['CategoryColor']>()
const groups = computed(() =>
  (['spending', 'income', 'saving', 'transfer', 'contribution'] as const)
    .map((key) => ({ key, rows: tree.value.filter((node) => node.category.kind === key) }))
    .filter((group) => group.rows.length),
)
const createOpen = ref(false)
const parent = ref<Category | null>(null)
const kind = ref<'income' | 'spending' | 'saving'>('spending')
const name = ref('')
const nameError = ref<string>()
const failure = ref<unknown>(null)
const kinds = computed(() => [
  { value: 'spending', label: t('categoryKind.spending') },
  { value: 'income', label: t('categoryKind.income') },
  { value: 'saving', label: t('categoryKind.saving') },
])

function clear(value: string) {
  name.value = value
  nameError.value = undefined
  failure.value = null
}

function startCreate(main: Category | null) {
  parent.value = main
  renameOpen.value = false
  icon.value = undefined
  color.value = undefined
  kind.value = 'spending'
  clear('')
  createOpen.value = true
}

async function create() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value) return
  failure.value = null
  const input: Schemas['CategoryInput'] = parent.value
    ? { space_id: spaceId.value, parent_id: parent.value.id, name: value }
    : { space_id: spaceId.value, kind: kind.value, name: value, icon: icon.value, color: color.value }
  try {
    await createCategory.mutateAsync(input)
    createOpen.value = false
    notify.success(t('categories.create.saved'))
  } catch (error) {
    failure.value = error
  }
}

const renameOpen = ref(false)
const renaming = ref<Category | null>(null)

function startRename(category: Category) {
  renaming.value = category
  icon.value = category.icon
  color.value = category.color
  clear(label(category))
  renameOpen.value = true
}

async function saveName(value: string | null) {
  if (!renaming.value) return
  failure.value = null
  try {
    const current = renaming.value
    await renameCategory.mutateAsync({
      id: current.id,
      name: value,
      ...(current.parent_id
        ? {}
        : {
            icon: icon.value === current.icon ? undefined : icon.value,
            color: color.value === current.color ? undefined : color.value,
          }),
    })
    renameOpen.value = false
    notify.success(t('categories.rename.saved'))
  } catch (error) {
    failure.value = error
  }
}

async function rename() {
  const value = name.value.trim()
  nameError.value = value ? undefined : messageKey('form.required')
  if (!value || !renaming.value) return
  // An unchanged translated name stays translated.
  const unchanged = value === label(renaming.value)
  if (unchanged && icon.value === renaming.value.icon && color.value === renaming.value.color) {
    renameOpen.value = false
    return
  }
  await saveName(unchanged ? renaming.value.name : value)
}

const deleteOpen = ref(false)
const deleting = ref<Category | null>(null)
const replacement = ref('')
const gone = computed(() =>
  items.value
    .filter((item) => item.id === deleting.value?.id || item.parent_id === deleting.value?.id)
    .map((item) => item.id),
)
const replacements = computed(() => [
  { value: '', label: t('categories.delete.none') },
  ...options(spaceId.value).filter((option) => !gone.value.includes(option.value)),
])
const deleteText = computed(() =>
  gone.value.length > 1 ? t('categories.delete.textWithChildren') : t('categories.delete.text'),
)

function startDelete(category: Category) {
  deleting.value = category
  renameOpen.value = false
  replacement.value = ''
  failure.value = null
  deleteOpen.value = true
}

async function remove() {
  if (!deleting.value) return
  failure.value = null
  try {
    await deleteCategory.mutateAsync({
      id: deleting.value.id,
      replacementId: replacement.value || undefined,
    })
    deleteOpen.value = false
    notify.success(t('categories.delete.done'))
  } catch (error) {
    failure.value = error
  }
}
const children = computed(
  () => tree.value.find((node) => node.category.id === renaming.value?.id)?.children ?? [],
)
const inherited = computed(() =>
  createOpen.value ? parent.value : items.value.find((item) => item.id === renaming.value?.parent_id),
)
function close() {
  renameOpen.value = false
  createOpen.value = false
}
watch(spaceId, () => {
  close()
  deleteOpen.value = false
})
</script>

<template>
  <ViewFrame
    :title="t('categories.title')"
    :description="t('categories.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('categories.empty.title')"
    :empty-text="t('categories.empty.text')"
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
      <UiButton class="max-md:h-11" @click="startCreate(null)">{{ t('categories.create.action') }}</UiButton>
    </template>
    <template #empty-action>
      <UiButton class="max-md:h-11" @click="startCreate(null)">{{ t('categories.create.action') }}</UiButton>
    </template>

    <div class="grid min-w-0 grid-cols-1 items-start gap-4 xl:grid-cols-2">
      <section v-for="group in groups" :key="group.key" class="min-w-0 wrap-anywhere">
        <header class="flex flex-wrap items-baseline justify-between gap-2 pb-2">
          <h2 class="font-semibold">{{ t(`categoryKind.${group.key}`) }}</h2>
          <p class="text-sm text-muted-foreground">{{ t('categories.count') }}</p>
        </header>
        <ul class="divide-y rounded-xl border bg-card px-4">
          <li v-for="node in group.rows" :key="node.category.id">
            <h3>
              <button
                type="button"
                class="flex min-h-16 w-full items-center gap-3 py-2 text-left"
                @click="startRename(node.category)"
              >
                <CategoryMark :mark="node.category" />
                <span class="min-w-0 flex-1 wrap-anywhere"
                  ><span class="block font-medium">{{ label(node.category) }}</span>
                  <span v-if="node.children.length" class="block text-sm text-muted-foreground">{{
                    node.children.map((child) => label(child)).join(', ')
                  }}</span><span v-else class="block text-sm text-muted-foreground">{{
                    t('categories.noChildren')
                  }}</span></span
                >
                <span class="tabular-nums">{{ count(node.category.month_count ?? 0) }}</span><ChevronRight
                  class="size-4 text-muted-foreground"
                  aria-hidden="true"
                />
              </button>
            </h3>
          </li>
        </ul>
      </section>
    </div>
    <template #dialogs>
      <CustomDetailPanel
        :open="createOpen || renameOpen"
        :title="
          createOpen
            ? parent
              ? t('categories.create.subTitle', { name: label(parent) })
              : t('categories.create.action')
            : t('categories.rename.title', { name: renaming ? path(renaming) : '' })
        "
        :description="
          createOpen
            ? parent
              ? t('categories.create.subText')
              : t('categories.create.text')
            : t('categories.usage', { count: count(renaming?.month_count ?? 0) })
        "
        :close-label="t('dialog.close')"
        @update:open="close"
      >
        <template v-if="renaming && renameOpen" #mark
          ><CategoryMark :mark="{ icon: inherited?.icon ?? icon, color: inherited?.color ?? color }"
        /></template>
        <form class="grid min-w-0 gap-4" novalidate @submit.prevent="createOpen ? create() : rename()">
          <p v-if="failure" role="alert">{{ textOf(failure) }}</p>
          <TextField
            v-model="name"
            :label="t('categories.name')"
            :error="nameError"
            :hint="renameOpen ? t('categories.rename.text') : undefined"
            :maxlength="100"
            required
          />
          <SelectField
            v-if="createOpen && !parent"
            v-model="kind"
            :label="t('categories.kind')"
            :options="kinds"
          />
          <p v-if="inherited" class="flex items-center gap-2">
            <CategoryMark :mark="inherited" /> {{ t('categories.inherited') }}
          </p>
          <CategoryStyle v-else v-model:icon="icon" v-model:color="color" />
          <UiButton
            v-if="renameOpen && renaming?.key && renaming.name"
            type="button"
            variant="outline"
            @click="saveName(null)"
            >{{ t('categories.rename.reset') }}</UiButton
          >
          <UiButton
            type="submit"
            :disabled="createCategory.isLoading.value || renameCategory.isLoading.value"
            >{{ createOpen ? t('categories.create.action') : t('form.save') }}</UiButton
          >
        </form>
        <template v-if="renameOpen && renaming && !isFixed(renaming)">
          <template v-if="!renaming.parent_id">
            <h3 class="font-semibold">{{ t('categories.children') }}</h3>
            <p class="text-sm text-muted-foreground">{{ t('categories.inherited') }}</p>
            <UiButton
              v-for="child in children"
              :key="child.id"
              variant="ghost"
              class="flex h-auto min-h-11 w-full justify-start gap-2 whitespace-normal"
              @click="startRename(child)"
            >
              <CategoryMark :mark="child" /><span class="sr-only">{{ t('categories.rename.action') }}</span
              >{{ label(child) }}<span class="ml-auto">{{ count(child.month_count ?? 0) }}</span
              ><ChevronRight aria-hidden="true" />
            </UiButton>
          </template>
          <div class="flex flex-wrap justify-between gap-2">
            <UiButton v-if="!renaming.parent_id" variant="outline" @click="startCreate(renaming)">{{
              t('categories.create.sub')
            }}</UiButton>
            <UiButton class="ml-auto" variant="destructive" @click="startDelete(renaming)">{{
              t('categories.delete.action')
            }}</UiButton>
          </div>
        </template>
      </CustomDetailPanel>
      <FormDialog
        v-model:open="deleteOpen"
        :title="t('categories.delete.title', { name: deleting ? path(deleting) : '' })"
        :description="deleteText"
        :submit-label="t('categories.delete.confirm')"
        :busy="deleteCategory.isLoading.value"
        :failure="failure"
        destructive
        @submit="remove"
      >
        <SelectField
          v-model="replacement"
          :label="t('categories.delete.replacement')"
          :hint="t('categories.delete.hint')"
          :options="replacements"
        />
      </FormDialog>
    </template>
  </ViewFrame>
</template>
