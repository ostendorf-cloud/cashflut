<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { modelInput } from '../utils/model'
import type { Schemas } from '@cashflut/api-client'
import {
  diagnostics,
  type AiLabels,
  type AiModel,
  type AiRequest,
  type AiSave,
  type AiSettings,
  type AiStatus,
  type AiTest,
} from '#ui/ai-settings'

const props = defineProps<{ active: boolean; space: Schemas['AiSpace']; label: string }>()
const { t, locale } = useI18n()
const session = useSessionStore()
const household = useHouseholdQuery()
const notify = useNotify()
const { writeModel, setAiEnabled } = useMutations()
const status = ref<AiStatus>()
const automationId = useId()
const storedThreshold = computed(() => String(props.space.auto_apply_threshold ?? 95))
const automatic = ref(props.space.auto_apply ?? true)
const threshold = ref(storedThreshold.value)
const dirty = computed(
  () => automatic.value !== (props.space.auto_apply ?? true) || threshold.value !== storedThreshold.value,
)
watch(
  () => props.space,
  (space, previous) => {
    if (automatic.value === (previous.auto_apply ?? true)) automatic.value = space.auto_apply ?? true
    if (threshold.value === String(previous.auto_apply_threshold ?? 95))
      threshold.value = storedThreshold.value
  },
)
const personal = computed(() => props.space.space_id === session.me?.personal_space_id)
const automationConsent = computed(() => t('settings.ai.consentThreshold', { score: storedThreshold.value }))
const consent = computed(() => t('settings.ai.text') + ' ' + automationConsent.value)
const validThreshold = computed(() => /^(?:100|[1-9]?[0-9])$/.test(threshold.value))
async function saveAutomation() {
  if (!dirty.value || !validThreshold.value || !props.space.enabled || setAiEnabled.isLoading.value) return
  try {
    await setAiEnabled.mutateAsync({
      spaceId: props.space.space_id,
      enabled: true,
      autoApply: automatic.value,
      threshold: Number(threshold.value),
    })
    notify.success(labels.value.updated)
  } catch (error) {
    notify.failure(error)
  }
}
const disclosure = useModelDisclosure()
const disclosureId = useId()
const removeOpen = ref(false)
watch(
  () => props.active,
  (active) => {
    if (!active) removeOpen.value = false
  },
)
const draft = ref<AiModel>()
const supplier = computed(() =>
  props.space.supplier_id === session.me?.id
    ? session.me?.name
    : (household.data.value?.members.find((m) => m.user_id === props.space.supplier_id)?.name ??
      props.space.supplier_id),
)
const settings = computed<AiSettings>(() => {
  const s = props.space
  const item = {
    id: s.revision!,
    protocol: s.provider === 'claude' ? ('claude' as const) : ('openai' as const),
    name: s.model ?? '',
    endpoint: s.destination ?? '',
    provider: s.destination ?? '',
    country: s.source === 'own' ? t('settings.ai.world') : t('settings.ai.local'),
    eligible: true,
  }
  return {
    subject: s.space_id,
    kind: s.space_id === session.me?.personal_space_id ? 'person' : 'organization',
    displayName: props.label,
    ...(s.source === 'operator' ? { operator: item } : {}),
    ...(s.source === 'own' ? { own: { ...item, hasKey: !!s.has_key } } : {}),
    ...(s.confirmed ? { consent: item.id } : {}),
  }
})
const labels = computed<AiLabels>(() => ({
  title: props.label,
  location: t('settings.model.location'),
  person: t('settings.model.person'),
  organization: t('settings.model.organization'),
  viewer: t('settings.model.viewer'),
  editor: t('settings.model.editor'),
  operator: t('settings.model.operator'),
  missing: t('settings.model.missing'),
  unavailable: t('settings.model.unavailable'),
  own: t('settings.model.own'),
  empty: t('settings.model.empty'),
  forbidden: t('settings.model.forbidden'),
  invalid: t('settings.model.invalid'),
  current: t('settings.model.current'),
  none: t('settings.model.none'),
  enable: t('settings.model.enable'),
  disable: t('settings.model.disable'),
  off: t('settings.model.off'),
  on: props.space.pending ? t('settings.ai.pending') : t('settings.model.on'),
  waiting: t('settings.model.waiting'),
  used: t('settings.model.used'),
  limit: t('settings.model.limit'),
  unlimited: t('settings.model.unlimited'),
  exhausted: t('settings.model.exhausted'),
  stored: t('settings.model.stored'),
  absent: t('settings.model.absent'),
  retain: t('settings.model.retain'),
  required: t('settings.model.required'),
  protocol: t('settings.model.protocol'),
  openai: t('settings.model.openai'),
  claude: t('settings.model.claude'),
  endpoint: t('settings.model.endpoint'),
  address: t('settings.model.address'),
  name: t('settings.model.name'),
  key: t('settings.model.key'),
  preset: t('settings.model.preset'),
  draft: t('settings.model.draft'),
  test: t('settings.model.test'),
  selected: t('settings.model.selected'),
  cost: t('settings.model.cost'),
  save: t('settings.model.save'),
  cancel: t('settings.model.cancel'),
  close: t('settings.model.close'),
  remove: t('settings.model.remove'),
  confirm: t('settings.model.confirm'),
  fallback: t('settings.model.fallback'),
  pending: t('settings.model.pending'),
  success: t('settings.model.success'),
  refused: t('settings.model.refused'),
  unknown: t('settings.model.unknown'),
  invalidAddress: t('settings.model.invalidAddress'),
  unreachable: t('settings.model.unreachable'),
  schema: t('settings.model.schema'),
  tools: t('settings.model.tools'),
  limited: t('settings.model.limited'),
  truncated: t('settings.model.truncated'),
  budget: t('settings.model.budget'),
  inconclusive: t('settings.model.inconclusive'),
  failed: t('settings.model.failed'),
  updated: t('settings.model.updated'),
}))
async function send(
  action: 'enable' | 'disable' | 'test' | 'save' | 'remove',
  request: AiRequest | AiSave | AiTest,
) {
  const s = props.space
  if (request.subject !== s.space_id || !s.revision) return
  const operation = { id: request.id, subject: request.subject }
  status.value = { ...operation, result: 'pending' }
  try {
    if (action === 'disable') {
      await setAiEnabled.mutateAsync({ spaceId: s.space_id, enabled: false })
      status.value = { ...operation, result: 'updated' }
      return
    }
    const entry = 'entry' in request ? request.entry : undefined
    const input: Schemas['AiDraft'] | undefined = entry
      ? modelInput(s.revision, entry)
      : action === 'test'
        ? {
            revision: s.revision,
            provider: s.provider === 'claude' ? 'claude' : 'openai',
            endpoint: s.destination!,
            model: s.model!,
            action: 'selected',
          }
        : undefined
    const response = await writeModel(s.space_id, s.revision, action, input)
    const result =
      'result' in response
        ? (diagnostics.find((value) => value === response.result) ?? 'inconclusive')
        : 'updated'
    if (action === 'save' || action === 'remove') notify.success(labels.value.updated)
    status.value = { ...operation, result }
  } catch (error) {
    status.value = { ...operation, result: 'failed' }
    notify.failure(error)
  }
}
</script>
<template>
  <div class="space-y-3">
    <CustomAiSettings
      class="[&_header]:pt-5! [&_dl]:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] [&_dl]:gap-y-2 [&_dd]:text-right max-sm:[&_header_section>div]:grid-cols-1 max-sm:[&_h3+div_dl]:grid-cols-1 max-sm:[&_h3+div_dl]:gap-y-0 max-sm:[&_h3+div_dd]:mb-2 max-sm:[&_h3+div_dd]:text-left max-sm:[&_h3+div:has(dl):has(>div+div)]:grid-cols-2 max-sm:[&_div:has(>h4+span)]:flex-wrap max-sm:[&_h4:has(+span)]:order-last max-sm:[&_h4:has(+span)]:basis-full"
      :class="{
        '[&_header+p]:hidden [&_[data-layout-frame=models]>div:has(>h3)]:mb-0! [&_[data-layout-frame=models]>div:has(>h3)]:rounded-b-none [&_[data-layout-frame=models]>div:has(>h3)]:border-b-0':
          space.source === 'own',
      }"
      :settings="settings"
      :presentation="{
        purpose: personal
          ? t('settings.ai.purpose')
          : space.enabled
            ? t('settings.ai.unanimous')
            : labels.editor,
        consent,
        modelHeading: t('settings.ai.choice'),
        connect: labels.draft,
        edit: labels.draft,
        sharing: {
          heading: t('settings.ai.disclosure'),
          detailsLabel: t('settings.ai.more'),
          ...disclosure,
          documentation: { href: '#' + disclosureId, label: t('settings.ai.details') },
        },
      }"
      :policy="{ edit: true, allowOwn: !!space.allow_own, approve: () => true }"
      :labels="labels"
      :locale="locale"
      :presets="[]"
      :usage="{ today: space.tokens_used ?? 0, limit: space.daily_tokens ?? null }"
      :status="status"
      :disclosure="{ selection: space.revision!, data: t('settings.ai.text') }"
      :draft-disclosure="draft ? { ...draft, provider: draft.endpoint, data: labels.cost } : undefined"
      @draft="draft = $event"
      @enable="send('enable', $event)"
      @disable="send('disable', $event)"
      @test="send('test', $event)"
      @remove="send('remove', $event)"
      @save="send('save', $event)"
    >
      <template v-if="space.confirmed && space.pending" #consent-status
        ><p role="status">{{ t('settings.ai.pending') }}</p></template
      >
      <template #sharing-details>
        <p>{{ t('settings.ai.text') }}</p>
      </template>
      <template #automation>
        <dl
          v-if="space.source === 'own' && space.destination"
          class="grid gap-x-2 rounded-b-xl border border-t-0 bg-card px-5 pb-5 text-sm wrap-anywhere"
        >
          <dt class="text-muted-foreground">{{ t('settings.model.name') }}</dt>
          <dd>{{ space.model }}</dd>
          <dt class="text-muted-foreground">{{ t('settings.model.endpoint') }}</dt>
          <dd>{{ space.destination }}</dd>
          <dt class="text-muted-foreground">{{ labels.location }}</dt>
          <dd>{{ t('settings.ai.world') }}</dd>
        </dl>
        <CustomSettingsCard
          v-if="space.enabled && space.auto_apply !== undefined"
          :title="t('settings.ai.automatic')"
          :description="t('settings.ai.undo')"
        >
          <template #action
            ><UiSwitch
              v-model="automatic"
              :disabled="setAiEnabled.isLoading.value"
              :aria-label="t('settings.ai.automatic')"
          /></template>
          <form class="space-y-3" @submit.prevent="saveAutomation">
            <CustomSettingsRow v-if="automatic">
              <UiLabel :for="automationId">{{ t('settings.ai.threshold') }}</UiLabel>
              <p class="text-sm text-muted-foreground">{{ t('settings.ai.below') }}</p>
              <template #control>
                <div class="grid w-64 max-w-full grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3">
                  <input
                    :id="automationId"
                    v-model="threshold"
                    type="range"
                    min="0"
                    max="100"
                    step="1"
                    :disabled="setAiEnabled.isLoading.value"
                    class="w-full min-w-0 accent-primary"
                  />
                  <output :for="automationId" class="font-semibold tabular-nums">{{ threshold }} %</output>
                  <div class="flex justify-between gap-2 text-xs text-muted-foreground">
                    <span>{{ t('settings.ai.moreAutomatic') }}</span><span class="text-right">{{
                      t('settings.ai.certain')
                    }}</span>
                  </div>
                </div>
              </template>
            </CustomSettingsRow>
            <UiButton
              v-if="dirty"
              class="min-h-11"
              type="submit"
              :disabled="!validThreshold || setAiEnabled.isLoading.value"
              >{{ t('form.save') }}</UiButton
            >
          </form>
        </CustomSettingsCard>
      </template>
    </CustomAiSettings>
    <div :id="disclosureId" tabindex="-1" class="hidden text-sm text-muted-foreground target:block">
      <p>{{ t('settings.ai.identifier', { id: space.space_id }) }}</p>
      <p v-if="space.has_key">{{ t('settings.ai.supplier', { name: supplier }) }}</p>
    </div>
    <template v-if="space.has_key && space.source !== 'own'">
      <p v-if="space.allow_own">{{ t('settings.ai.unreadable') }}</p>
      <UiButton variant="outline" @click="removeOpen = true">{{ labels.remove }}</UiButton>
      <ConfirmDialog
        v-model:open="removeOpen"
        :title="labels.confirm"
        :description="labels.fallback"
        :confirm-label="labels.remove"
        @confirm="send('remove', { subject: space.space_id, id: space.space_id })"
      />
    </template>
    <div v-if="space.confirmed && space.automation_pending" class="space-y-2">
      <p>{{ t('settings.ai.automationPending') }}</p>
      <p v-if="!space.automation_confirmed">{{ automationConsent }}</p>
      <UiButton
        v-if="!space.automation_confirmed"
        class="min-h-11"
        :disabled="status?.result === 'pending'"
        @click="send('enable', { subject: space.space_id, id: space.space_id })"
        >{{ t('settings.ai.acknowledge') }}</UiButton
      >
    </div>
  </div>
</template>
