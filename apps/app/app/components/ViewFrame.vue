<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { CircleAlert, RefreshCw } from '@lucide/vue'

// The frame every view has: a title and the four states. Loading is a skeleton, empty names the
// next step, an error offers a retry, content is the slot. An error next to content that is
// already there shows above the content.
const props = defineProps<{
  title: string
  reportActions?: boolean
  compactHeader?: boolean
  description?: string
  status: ViewStatus
  error?: unknown
  emptyTitle: string
  emptyText: string
}>()

const emit = defineEmits<{ retry: [] }>()
const { t } = useI18n()

const textOf = useErrorText()
const errorText = computed(() => textOf(props.error))
</script>

<template>
  <CustomPageFrame :kind="$slots.aside ? 'split' : 'full'" :aria-busy="status === 'loading'">
    <template #header>
      <div class="flex min-w-0 flex-col gap-6">
        <slot name="back" />
        <header
          class="flex justify-between"
          :class="compactHeader ? 'flex-wrap items-start gap-x-1 gap-y-3' : 'flex-wrap items-end gap-4'"
        >
          <div
            class="flex max-w-2xl min-w-0 flex-col gap-1"
            :class="compactHeader && 'grow basis-28 wrap-anywhere'"
          >
            <h1 tabindex="-1" class="text-xl font-semibold break-words outline-none">{{ title }}</h1>
            <slot name="description"
              ><p v-if="description" class="text-sm text-muted-foreground">{{ description }}</p></slot
            >
          </div>
          <div
            v-if="$slots.actions"
            class="flex flex-wrap items-center gap-2"
            :class="[
              compactHeader && 'md:shrink-0',
              reportActions &&
                'max-md:w-full max-md:[&>*]:grow max-md:[&>[role=group]]:flex-wrap max-md:[&>[role=group]>*]:grow max-md:[&_[aria-pressed]]:grow',
            ]"
          >
            <slot name="actions" />
          </div>
        </header>
      </div>
    </template>
    <div class="flex min-w-0 flex-col gap-6">
      <slot name="banner" />
      <slot name="filters" />

      <div v-if="status === 'loading'" role="status" class="flex flex-col gap-3">
        <span class="sr-only">{{ t('states.loading') }}</span>
        <UiSkeleton v-for="n in 3" :key="n" class="h-16" />
      </div>

      <UiAlert v-else-if="status === 'error'" variant="destructive" role="alert">
        <CircleAlert />
        <UiAlertTitle>{{ t('states.error.title') }}</UiAlertTitle>
        <UiAlertDescription>
          <p>{{ errorText }}</p>
          <UiButton variant="outline" size="sm" class="mt-3" @click="emit('retry')">
            <RefreshCw />
            {{ t('states.error.retry') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>

      <UiEmpty v-else-if="status === 'empty'" class="border border-dashed">
        <UiEmptyHeader>
          <UiEmptyTitle>{{ emptyTitle }}</UiEmptyTitle>
          <UiEmptyDescription>{{ emptyText }}</UiEmptyDescription>
        </UiEmptyHeader>
        <UiEmptyContent v-if="$slots['empty-action']">
          <slot name="empty-action" />
        </UiEmptyContent>
      </UiEmpty>

      <template v-else>
        <UiAlert v-if="error" variant="destructive" role="alert">
          <CircleAlert />
          <UiAlertDescription>
            <p>{{ errorText }}</p>
            <UiButton variant="outline" size="sm" class="mt-3" @click="emit('retry')">
              {{ t('states.error.retry') }}
            </UiButton>
          </UiAlertDescription>
        </UiAlert>
        <slot />
      </template>
      <!-- What also stands below an empty list. -->
      <slot v-if="status === 'content' || status === 'empty'" name="below" />
      <!-- Dialogs of the view. They are always there: a button in the empty state opens one too. -->
      <slot name="dialogs" />
    </div>
    <template v-if="$slots.aside && status === 'content'" #aside>
      <div class="flex min-w-0 flex-col gap-6"><slot name="aside" /></div>
    </template>
  </CustomPageFrame>
</template>
