<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A new question and the earlier conversations.
const { t } = useI18n()
const localePath = useLocalePath()
const router = useRouter()
const notify = useNotify()
const { dateTime } = useFormat()
const { blocked, spaces } = useQuestionAccess()
const { createConversation } = useMutations()
const query = useConversationsQuery()
useHead({ title: () => t('questions.title') })

const items = computed(() => query.data.value?.items ?? [])
const status = computed(() => pickViewStatus(query.status.value, items.value.length))
const text = ref('')
const selected = ref('')
const session = useSessionStore()
const target = computed(() =>
  spaces.value.length === 1
    ? spaces.value[0]
    : spaces.value.find((space) => space.space_id === selected.value),
)
watch(
  () => spaces.value.map((s) => s.space_id + s.revision).join(','),
  () => {
    selected.value = ''
  },
)
watch(
  () => target.value?.revision,
  () => {
    text.value = ''
  },
)

async function ask(question: string) {
  try {
    if (!target.value) return
    const conversation = await createConversation.mutateAsync({ question, space_id: target.value.space_id })
    text.value = ''
    await router.push(localePath(`/questions/${conversation.id}`))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <ViewFrame
    class="max-w-3xl"
    :title="t('questions.title')"
    :description="t('questions.description')"
    :status="status"
    :error="query.error.value"
    :empty-title="t('questions.empty.title')"
    :empty-text="t('questions.empty.text')"
    @retry="query.refetch()"
  >
    <template #banner>
      <QuestionNotices />
    </template>
    <template #filters>
      <label v-if="spaces.length > 1" class="flex flex-col gap-2 text-sm font-medium">
        {{ t('questions.area') }}
        <select v-model="selected" class="min-h-11 rounded-md border bg-background px-3">
          <option disabled value="">{{ t('questions.choose') }}</option>
          <option v-for="space in spaces" :key="space.space_id" :value="space.space_id">
            {{
              space.space_id === session.me?.personal_space_id
                ? t('settings.ai.personal')
                : session.household?.name
            }}
            · {{ space.destination }}
          </option>
        </select>
      </label>
      <p v-if="target?.destination" class="break-all text-sm text-muted-foreground">
        {{ target.destination }} · {{ target.model }}
      </p>
      <QuestionForm
        v-model="text"
        :label="t('questions.field')"
        :hint="t('questions.example')"
        :busy="createConversation.isLoading.value"
        :disabled="blocked || !target"
        @ask="ask"
      />
    </template>

    <section class="flex min-w-0 flex-col gap-3" aria-labelledby="conversations">
      <h2 id="conversations" class="font-semibold">{{ t('questions.earlier') }}</h2>
      <ul class="divide-y rounded-lg border bg-card">
        <li v-for="item in items" :key="item.id">
          <NuxtLink
            :to="localePath(`/questions/${item.id}`)"
            class="flex min-h-11 flex-col gap-1 p-3 hover:bg-muted"
          >
            <span class="break-words">{{ item.title }}</span>
            <span class="text-sm text-muted-foreground">{{ dateTime(item.updated_at) }}</span>
          </NuxtLink>
        </li>
      </ul>
    </section>
  </ViewFrame>
</template>
