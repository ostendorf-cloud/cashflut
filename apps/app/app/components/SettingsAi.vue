<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Sparkles } from '@lucide/vue'
defineProps<{ active: boolean }>()
// The switches of the category suggestions, what the model gets and what it used today.
const { t } = useI18n()
const session = useSessionStore()
const { count } = useFormat()
const notify = useNotify()
const { setAiEnabled } = useMutations()

const query = useAiQuery()
const ai = computed(() => query.data.value)

const disclosure = useModelDisclosure()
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
    <ChoiceGroup
      v-if="switches.length > 1"
      :label="t('contracts.view.label')"
      :model-value="selected?.id"
      :options="
        switches.map((entry) => ({
          value: entry.id,
          label: entry.note ? t('counting.home') : t('contracts.view.person'),
        }))
      "
      @update:model-value="choose"
    />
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
      <div v-for="entry in selected ? [selected] : []" :key="entry.id" class="flex flex-col gap-1">
        <SpaceModel
          v-if="entry.space?.revision"
          :key="entry.space.revision"
          :active="active"
          :space="entry.space"
          :label="entry.label"
        />
        <template v-else
          ><section class="rounded-xl border bg-card p-5">
            <CustomSettingsRow>
              <div class="flex items-center gap-3">
                <CustomMark color-key="ai" tone="violet"><Sparkles class="size-5" /></CustomMark>
                <div>
                  <h2 class="font-semibold">
                    <label :for="'ai-' + entry.id">{{ entry.label }}</label>
                  </h2>
                  <p :id="'ai-' + entry.id + '-note'" class="text-sm text-muted-foreground">
                    {{ entry.note || t('settings.ai.purpose') }}
                  </p>
                </div>
              </div>
              <template #control>
                <UiSwitch
                  :id="`ai-${entry.id}`"
                  :model-value="entry.enabled"
                  :disabled="setAiEnabled.isLoading.value || (!ai.available && !entry.enabled)"
                  :aria-describedby="entry.note ? `ai-${entry.id}-note` : undefined"
                  @update:model-value="(value: boolean) => set(entry.id, value)"
                />
              </template>
            </CustomSettingsRow>
            <div class="-mx-5 mt-4 grid gap-3 border-t px-5 pt-4 text-sm sm:grid-cols-3">
              <div v-for="(group, key) in disclosure" :key="key">
                <h3
                  class="font-semibold"
                  :class="{ 'text-success': key === 'sent', 'text-destructive': key === 'never' }"
                >
                  {{ group.label }}
                </h3>
                <p v-for="item in group.items" :key="item">{{ item }}</p>
              </div>
            </div>
            <details class="mt-2 text-sm">
              <summary class="cursor-pointer">{{ t('settings.ai.more') }}</summary>
              <p>{{ t('settings.ai.text') }}</p>
            </details>
          </section>
          <CustomSettingsCard class="mt-4" :title="t('settings.ai.choice')">
            <p class="text-sm wrap-anywhere">
              {{ ai.model ? t('settings.ai.model', { model: ai.model }) : t('settings.ai.unconfigured') }}
            </p>
            <div v-if="used" class="grid gap-1">
              <p class="text-sm tabular-nums">{{ used.text }}</p>
              <StatisticsBar :length="used.length" />
            </div>
          </CustomSettingsCard>
        </template>
      </div>
    </template>
  </div>
</template>
