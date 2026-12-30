<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { GripVertical, Trash2 } from '@lucide/vue'
import type { Account } from '@cashflut/api-client'
import type { Layout } from '../composables/useAccountOrder'

const layout = defineModel<Layout>({ required: true })
const props = defineProps<{ items: Account[]; busy: boolean }>()
const { t } = useI18n()
const accounts = computed(() => new Map(props.items.map((a) => [a.id, a])))
const groups = computed(() => [
  ...layout.value.groups,
  { id: 'unsorted', name: t('arrange.unsorted'), accounts: layout.value.unsorted },
])
const options = computed(() => groups.value.map((g) => ({ label: g.name, value: g.id })))
const panel = ref(false)
const source = ref('')
const row = ref('')
const destination = ref('')
const position = ref(1)
const moving = computed(() => groups.value.find((g) => g.id === source.value))
const end = computed(() =>
  row.value
    ? (groups.value.find((g) => g.id === destination.value)?.accounts.length ?? 0) +
      (destination.value === source.value ? 0 : 1)
    : layout.value.groups.length,
)
function focus(id: string) {
  nextTick(() => document.getElementById(id)?.focus())
}
function start(group: string, id = '', open = true) {
  source.value = destination.value = group
  row.value = id
  position.value =
    1 + (id ? moving.value!.accounts.indexOf(id) : layout.value.groups.findIndex((g) => g.id === group))
  panel.value = open
}
function move() {
  const from = moving.value
  const to = groups.value.find((g) => g.id === destination.value)
  if (!from || !to) return
  if (row.value) {
    const i = from.accounts.indexOf(row.value)
    if (i < 0) return
    from.accounts.splice(i, 1)
    to.accounts.splice(position.value - 1, 0, row.value)
  } else {
    const list = layout.value.groups
    const [group] = list.splice(
      list.findIndex((g) => g.id === source.value),
      1,
    )
    if (group) list.splice(position.value - 1, 0, group)
  }
  panel.value = false
  focus('move-' + (row.value || source.value))
}
function drop(group: string, id?: string) {
  if (!source.value || panel.value) return
  const target = groups.value.find((g) => g.id === group)!
  destination.value = group
  position.value = row.value
    ? id
      ? target.accounts.indexOf(id) + 1
      : end.value
    : groups.value.indexOf(target) + 1
  move()
  source.value = ''
}
function add() {
  const id = arrangementId()
  layout.value.groups.push({ id, name: '', accounts: [] })
  focus('name-' + id)
}
const deleting = ref(false)
const target = ref('')
const targetGroup = computed(() => layout.value.groups.find((g) => g.id === target.value))
function askRemove(id: string) {
  target.value = id
  deleting.value = true
}
watch(deleting, (open) => {
  if (!open) requestAnimationFrame(() => focus(targetGroup.value ? 'delete-' + target.value : 'add-group'))
})
function remove() {
  const id = target.value
  const index = layout.value.groups.findIndex((g) => g.id === id)
  const group = layout.value.groups[index]
  if (!group) return
  layout.value.unsorted.push(...group.accounts)
  layout.value.groups.splice(index, 1)
}
watch(panel, (open) => {
  if (!open) focus('move-' + (row.value || source.value))
})
defineExpose({ add })
</script>
<template>
  <ConfirmDialog
    v-model:open="deleting"
    :title="t('arrange.remove')"
    :description="t('arrange.confirm', { name: targetGroup?.name })"
    :confirm-label="t('arrange.delete')"
    @confirm="remove"
  />
  <div :inert="busy" class="grid items-start gap-5 @6xl/page-frame:grid-cols-2">
    <section
      v-for="group in groups"
      :key="group.id"
      class="min-w-0 rounded-lg border bg-card"
      :aria-label="group.name || t('arrange.groupName')"
      @dragover.prevent
      @drop.prevent="drop(group.id)"
    >
      <div class="flex flex-wrap items-center gap-2 p-3">
        <template v-if="group.id !== 'unsorted'">
          <UiButton
            :id="'move-' + group.id"
            variant="ghost"
            class="size-11"
            draggable="true"
            :aria-label="t('arrange.moveName', { name: group.name })"
            @dragstart="start(group.id, '', false)"
            @dragend="source = ''"
            @click="start(group.id)"
            ><GripVertical
          /></UiButton>
          <UiInput
            :id="'name-' + group.id"
            v-model="group.name"
            class="min-w-24 flex-1 max-md:h-11"
            :aria-label="t('arrange.groupName')"
            maxlength="200"
          />
          <UiButton
            :id="'delete-' + group.id"
            variant="ghost"
            class="size-11"
            :aria-label="t('arrange.remove')"
            @click="askRemove(group.id)"
            ><Trash2
          /></UiButton>
        </template>
        <h2 v-else>{{ group.name }}</h2>
      </div>
      <template v-for="id in group.accounts" :key="id">
        <div v-if="accounts.has(id)" @dragover.prevent @drop.stop.prevent="drop(group.id, id)">
          <CustomDetailRow
            :id="'move-' + id"
            :title="accounts.get(id)!.name"
            :subtitle="
              [
                accounts.get(id)!.institution?.name,
                accounts.get(id)!.space.kind === 'household' ? t('arrange.household') : '',
              ]
                .filter(Boolean)
                .join(' · ')
            "
            :aria-label="t('arrange.moveName', { name: accounts.get(id)!.name })"
            draggable="true"
            @dragstart="start(group.id, id, false)"
            @dragend="source = ''"
            @open="start(group.id, id)"
          >
            <template #mark
              ><span class="flex items-center"
                ><GripVertical aria-hidden="true" /><BankLogo :account="accounts.get(id)" /></span
            ></template>
            <template #decision
              ><UiButton variant="outline" class="max-md:h-11" @click="start(group.id, id)">{{
                t('arrange.move')
              }}</UiButton></template
            >
          </CustomDetailRow>
        </div>
      </template>
    </section>
  </div>
  <CustomDetailPanel
    v-model:open="panel"
    :title="t('arrange.moveName', { name: accounts.get(row)?.name ?? moving?.name ?? '' })"
    :close-label="t('arrange.cancel')"
  >
    <form class="space-y-4" @submit.prevent="move">
      <CustomSelect
        v-if="row"
        v-model="destination"
        :label="t('arrange.destination')"
        :options="options"
        :search-label="t('arrange.find')"
        :empty-text="t('arrange.none')"
        @update:model-value="position = 1"
      />
      <label class="block"
        >{{ t('arrange.position')
        }}<UiInput v-model.number="position" type="number" min="1" :max="end" required
      /></label>
      <UiButton type="submit">{{ t('arrange.move') }}</UiButton>
    </form>
  </CustomDetailPanel>
</template>
