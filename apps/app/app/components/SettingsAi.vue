<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{ active: boolean }>()
// The switches of the category suggestions, what the model gets and what it used today.
const { t } = useI18n()
const session = useSessionStore()
const { count } = useFormat()
const notify = useNotify()
const { setAiEnabled } = useMutations()

const query = useAiQuery()
const ai = computed(() => query.data.value)

const switches = computed(() => {
  const personal = session.me?.personal_space_id
  const household = session.household
  return [
    ...(personal ? [{ id: personal, label: t('settings.ai.personal'), note: '' }] : []),
    ...(household
      ? [
          {
            id: household.id,
            label: t('settings.ai.household', { name: household.name }),
            note: t('settings.ai.householdNote'),
          },
        ]
      : []),
  ].map((entry) => ({
    ...entry,
    space: ai.value?.spaces.find((space) => space.space_id === entry.id),
    enabled: ai.value?.spaces.some((space) => space.space_id === entry.id && space.enabled) ?? false,
  }))
})

const route = useRoute()
const router = useRouter()
const selected = computed(
  () =>
    switches.value.find((s) => route.query.scope === 'household' && s.id === session.household?.id) ??
    switches.value[0],
)
function choose(id: string) {
  void router.replace({
    query: { ...route.query, scope: id === session.household?.id ? 'household' : undefined },
    hash: route.hash,
  })
}

const used = computed(() => {
  const status = ai.value
  if (!status?.daily_tokens) return null
  return {
    text: t('settings.ai.used', { used: count(status.tokens_used), limit: count(status.daily_tokens) }),
    length: Math.min(100, (status.tokens_used / status.daily_tokens) * 100),
  }
})

async function set(spaceId: string, enabled: boolean) {
  try {
    await setAiEnabled.mutateAsync({ spaceId, enabled })
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <div class="grid gap-4">
    <div
      v-if="switches.length > 1"
      class="flex w-fit max-w-full flex-wrap gap-1 rounded-lg bg-muted p-1"
      role="group"
      :aria-label="t('contracts.view.label')"
    >
      <UiButton
        v-for="entry in switches"
        :key="entry.id"
        :aria-pressed="selected?.id === entry.id"
        :variant="selected?.id === entry.id ? 'secondary' : 'ghost'"
        @click="choose(entry.id)"
        >{{ entry.note ? t('counting.home') : t('contracts.view.person') }}</UiButton
      >
    </div>
    <details v-if="!selected?.space?.revision" open class="text-sm text-muted-foreground">
      <summary class="cursor-pointer py-2">{{ t('settings.ai.disclosure') }}</summary>
      {{ t('settings.ai.text') }}
    </details>
    <div v-if="!ai && query.status.value !== 'error'" role="status">
      <span class="sr-only">{{ t('states.loading') }}</span>
      <UiSkeleton class="h-16" />
    </div>
    <UiAlert v-else-if="!ai" variant="destructive" role="alert">
      <UiAlertDescription>
        <p>{{ t('settings.ai.failed') }}</p>
        <UiButton variant="outline" size="sm" class="mt-3" @click="query.refetch()">
          {{ t('states.error.retry') }}
        </UiButton>
      </UiAlertDescription>
    </UiAlert>
    <template v-else>
      <p v-if="!selected?.space?.revision" class="text-sm break-words">
        {{ ai.model ? t('settings.ai.model', { model: ai.model }) : t('settings.ai.unconfigured') }}
      </p>
      <div v-for="entry in selected ? [selected] : []" :key="entry.id" class="flex flex-col gap-1">
        <SpaceModel
          v-if="entry.space?.revision"
          :key="entry.space.revision"
          :active="active"
          :space="entry.space"
          :label="entry.label"
        />
        <div v-else class="flex min-h-11 items-center gap-3">
          <UiSwitch
            :id="`ai-${entry.id}`"
            :model-value="entry.enabled"
            :disabled="setAiEnabled.isLoading.value || (!ai.available && !entry.enabled)"
            :aria-describedby="entry.note ? `ai-${entry.id}-note` : undefined"
            @update:model-value="(value: boolean) => set(entry.id, value)"
          />
          <UiLabel :for="`ai-${entry.id}`" class="font-normal">{{ entry.label }}</UiLabel>
        </div>
        <p
          v-if="entry.note && !entry.space?.revision"
          :id="`ai-${entry.id}-note`"
          class="text-sm text-muted-foreground"
        >
          {{ entry.note }}
        </p>
      </div>
      <div v-if="used && !selected?.space?.revision" class="flex flex-col gap-1">
        <p class="text-sm tabular-nums">{{ used.text }}</p>
        <StatisticsBar :length="used.length" />
      </div>
    </template>
  </div>
</template>
