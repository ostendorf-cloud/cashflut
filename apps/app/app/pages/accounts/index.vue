<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { UserPlus } from '@lucide/vue'
import { ApiError, type Account } from '@cashflut/api-client'

import type { Layout, Preferences } from '../../composables/useAccountOrder'

const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('accounts.title') })

function retry() {
  return Promise.all([accounts.refetch(), preferences.refetch()])
}
const addOpen = ref(false)
const { accounts, preferences, items, settings, groups } = useAccountOrder()
const received = useReceivedInvitationsQuery()
const invitations = computed(() => received.data.value?.items ?? [])
const { money } = useFormat()
const errorText = useErrorText()
const status = computed(() =>
  preferences.error.value
    ? 'error'
    : !settings.value
      ? 'loading'
      : pickViewStatus(accounts.status.value, items.value.length),
)
const shown = computed(() => groups.value.filter((g) => g.items.length))
const current = computed(() => settings.value?.arrangements.find((a) => a.id === settings.value?.selected))
const draft = ref<Layout>()
const base = ref<Preferences>()
const editor = useTemplateRef('editor')
const saving = ref(false)
const deleting = ref(false)
const target = ref<Preferences>()
function beforeUnload(event: BeforeUnloadEvent) {
  if (draft.value) event.preventDefault()
}
onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onUnmounted(() => window.removeEventListener('beforeunload', beforeUnload))
function focusMenu() {
  requestAnimationFrame(() => document.querySelector<HTMLButtonElement>('#layout-menu button')?.focus())
}
watch(deleting, (open) => {
  if (!open) focusMenu()
})
function removeLayout() {
  const v = target.value
  if (v)
    return save({
      ...v,
      selected: 'kind',
      sort: 'name',
      arrangements: v.arrangements.filter((a) => a.id !== v.selected),
    })
}
const failure = ref('')
const renamed = ref(false)
const conflict = ref(false)
function keepCopy() {
  if (!settings.value || !draft.value) return
  if (settings.value.arrangements.length >= 10) {
    failure.value = t('arrange.limit')
    return
  }
  base.value = settings.value
  draft.value.id = arrangementId()
  conflict.value = false
  failure.value = ''
  document.querySelector<HTMLInputElement>('#layout-name')?.select()
}
const saveLayout = useSaveLayout()
function sum(rows: Account[]) {
  const { amounts, incomplete } = totals(rows, true)
  return amounts.length
    ? [
        ...amounts.map((a) => money(a.value, a.currency)),
        ...(incomplete ? [t('arrange.incomplete')] : []),
      ].join(' · ')
    : t('arrange.missing')
}
const option = (value: string) => ({ value, label: t(`arrange.${value}`) })
const menus = computed(() => [
  { key: 'preset', label: t('arrange.group'), options: ['kind', 'bank', 'space'].map(option) },
  {
    key: 'custom',
    label: t('arrange.custom'),
    options: [
      ...(settings.value?.arrangements ?? []).map((a) => ({ value: a.id, label: a.name })),
      ...['new', ...(current.value ? ['edit', 'rename', 'delete'] : [])].map(option),
    ],
  },
  {
    key: 'sort',
    label: t('arrange.sort'),
    options: ['name', 'amount', ...(current.value ? ['manual'] : [])].map(option),
  },
])
function exit() {
  conflict.value = false
  draft.value = undefined
  base.value = undefined
  failure.value = ''
  focusMenu()
}
async function save(value: Preferences) {
  if (saving.value || accounts.error.value) return
  saving.value = true
  failure.value = ''
  try {
    await accounts.refetch()
    if (accounts.error.value || !accounts.data.value) return
    const visible = new Set(items.value.map((item) => item.id))
    const keep = (id: string) => visible.has(id)
    await saveLayout.mutateAsync({
      ...value,
      arrangements: value.arrangements.map((a) => ({
        ...a,
        unsorted: a.unsorted.filter(keep),
        groups: a.groups.map((g) => ({ ...g, accounts: g.accounts.filter(keep) })),
      })),
    })
    exit()
  } catch (error) {
    failure.value = errorText(error)
    if (error instanceof ApiError && error.status === 409) {
      conflict.value = !!draft.value
      await preferences.refetch()
    }
  } finally {
    saving.value = false
  }
}
function select(key: string, value: string) {
  const v = settings.value
  if (!v || saving.value) return
  if (key === 'sort') return save({ ...v, sort: value as Preferences['sort'] })
  if (value === 'delete') {
    target.value = v
    deleting.value = true
    return
  }
  if (['new', 'edit', 'rename'].includes(value)) {
    const copy = value === 'new'
    if (copy && v.arrangements.length >= 10) {
      failure.value = t('arrange.limit')
      return
    }
    renamed.value = value === 'rename'
    base.value = v
    const source = copy
      ? groups.value
      : groupAccounts(items.value, { ...v, sort: 'manual' }, (key) => t(`arrange.${key}`), locale.value)
    draft.value = {
      id: copy ? arrangementId() : v.selected,
      name: copy ? '' : current.value!.name,
      groups: source
        .filter((g) => g.id !== 'unsorted' && (g.items.length || g.bucket || current.value))
        .map((g) => ({
          id: copy ? arrangementId() : g.id,
          name: g.name,
          bucket: g.bucket,
          accounts: g.items.map((a) => a.id),
        })),
      unsorted: source.find((g) => g.id === 'unsorted')?.items.map((a) => a.id) ?? [],
    }
    failure.value = ''
    requestAnimationFrame(() => document.querySelector<HTMLInputElement>('#layout-name')?.select())
    return
  }
  return save({
    ...v,
    selected: value,
    sort: key === 'custom' ? 'manual' : v.sort === 'manual' ? 'name' : v.sort,
  })
}
function done() {
  const v = base.value,
    a = draft.value
  if (!v || !a) return
  const original = renamed.value ? v.arrangements.find((item) => item.id === a.id) : undefined
  const source = original ?? a
  const layout = {
    ...source,
    name: a.name.trim(),
    groups: source.groups.map((g) => ({ ...g, name: g.name.trim() })),
  }
  const exists = v.arrangements.some((g) => g.id === a.id)
  return save({
    ...v,
    selected: a.id,
    sort: renamed.value ? v.sort : 'manual',
    arrangements: exists
      ? v.arrangements.map((g) => (g.id === a.id ? layout : g))
      : [...v.arrangements, layout],
  })
}
// The person who manages a household account is named when it is someone else.
const managerName = (account: Account) =>
  account.managed_by.user_id === session.me?.id ? null : account.managed_by.name || account.managed_by.email
</script>

<template>
  <ViewFrame
    :title="t('accounts.title')"
    :status="status"
    :error="accounts.error.value ?? preferences.error.value"
    :description="
      draft && !renamed
        ? t('arrange.hint')
        : status === 'content'
          ? t('arrange.total', { amount: sum(items) })
          : undefined
    "
    :empty-title="t('accounts.empty.title')"
    :empty-text="t('accounts.empty.text')"
    @retry="retry"
  >
    <template v-if="status !== 'empty'" #actions>
      <template v-if="draft">
        <UiInput
          id="layout-name"
          v-model="draft.name"
          :disabled="saving"
          class="w-48"
          maxlength="200"
          :aria-label="t('arrange.layout')"
          :placeholder="t('arrange.layout')"
        />
        <UiButton
          v-if="!renamed"
          id="add-group"
          :disabled="saving"
          variant="outline"
          @click="editor?.add()"
          >{{ t('arrange.add') }}</UiButton
        >
        <UiButton variant="outline" :disabled="saving" @click="exit">{{ t('arrange.cancel') }}</UiButton>
        <UiButton
          :disabled="
            saving ||
            conflict ||
            !draft.name.trim() ||
            draft.groups.some((g) => !g.name.trim()) ||
            !!accounts.error.value
          "
          @click="done"
          >{{ t('arrange.done') }}</UiButton
        >
      </template>
      <template v-else>
        <div
          v-if="settings && status === 'content' && !accounts.error.value"
          id="layout-menu"
          class="max-w-full [&_button]:max-w-full [&_button]:whitespace-normal [&_button]:break-all"
        >
          <CustomListMenu
            :label="current?.name ?? option(settings.selected).label"
            :groups="menus"
            :selection="{ preset: settings.selected, custom: settings.selected, sort: settings.sort }"
            @select="select"
          />
        </div>
        <UiButton class="max-md:h-11" @click="addOpen = true">{{ t('accounts.add.action') }}</UiButton>
      </template>
    </template>
    <template #banner
      ><p v-if="failure" role="alert">{{ failure }}</p>
      <UiButton v-if="conflict" variant="outline" @click="keepCopy">{{ t('arrange.keepCopy') }}</UiButton>
      <UiAlert v-if="invitations.length > 0">
        <UserPlus aria-hidden="true" />
        <UiAlertTitle>{{ t('accounts.invitation.title', invitations.length) }}</UiAlertTitle>
        <UiAlertDescription>
          <NuxtLink :to="localePath('/household')" class="inline-block py-1 underline underline-offset-4">
            {{ t('accounts.invitation.action') }}
          </NuxtLink>
        </UiAlertDescription>
      </UiAlert>
    </template>
    <template #empty-action>
      <div class="flex flex-wrap justify-center gap-2">
        <UiButton as-child class="max-md:h-11">
          <NuxtLink :to="localePath('/connections')">{{ t('accounts.empty.action') }}</NuxtLink>
        </UiButton>
        <UiButton variant="outline" class="max-md:h-11" @click="addOpen = true">
          {{ t('accounts.add.action') }}
        </UiButton>
      </div>
    </template>
    <template #dialogs>
      <AddAccount v-model:open="addOpen" />
      <ConfirmDialog
        v-model:open="deleting"
        :title="t('arrange.delete')"
        :description="
          t('arrange.confirm', { name: target?.arrangements.find((a) => a.id === target?.selected)?.name })
        "
        :confirm-label="t('arrange.delete')"
        @confirm="removeLayout"
      />
    </template>

    <ArrangementEditor v-if="draft && !renamed" ref="editor" v-model="draft" :busy="saving" :items="items" />
    <div v-else class="grid items-start gap-6" :class="{ '@4xl/page-frame:grid-cols-2': shown.length > 1 }">
      <section
        v-for="group in shown"
        :key="group.id"
        class="min-w-0 overflow-hidden rounded-lg border bg-card"
        :aria-label="group.name"
      >
        <header class="flex flex-wrap justify-between gap-2 border-b p-4 font-semibold">
          <h2 class="break-all">{{ group.name }}</h2>
          <span class="tabular-nums">{{ sum(group.items) }}</span>
        </header>
        <ul class="divide-y">
          <AccountRow
            v-for="account in group.items"
            :key="account.id"
            :account="account"
            :to="localePath(`/accounts/${account.id}`)"
            :manager="managerName(account)"
          />
        </ul>
      </section>
    </div>
  </ViewFrame>
</template>
