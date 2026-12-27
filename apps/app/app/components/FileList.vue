<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts" generic="T extends { id: string; name: string; size_bytes: number }">
import { Download, Trash2 } from '@lucide/vue'

// The stored files of one thing, each with its size and the buttons to download and delete it.
defineProps<{
  label: string
  files: T[]
  /** False while the file store does not answer. */
  canDownload: boolean
  downloadLabel: (name: string) => string
  deleteLabel: (name: string) => string
}>()
const emit = defineEmits<{ download: [file: T]; remove: [file: T] }>()
const { locale } = useI18n()
</script>

<template>
  <ul class="divide-y rounded-lg border" :aria-label="label">
    <li v-for="file in files" :key="file.id" class="flex flex-wrap items-center gap-2 p-3">
      <div class="flex min-w-0 flex-1 flex-col">
        <p class="text-sm break-all">{{ file.name }}</p>
        <p class="text-xs text-muted-foreground">{{ fileSize(locale, file.size_bytes) }}</p>
      </div>
      <UiButton
        v-if="canDownload"
        type="button"
        variant="outline"
        size="icon"
        class="max-md:size-11"
        :aria-label="downloadLabel(file.name)"
        @click="emit('download', file)"
      >
        <Download aria-hidden="true" />
      </UiButton>
      <UiButton
        type="button"
        variant="outline"
        size="icon"
        class="max-md:size-11"
        :aria-label="deleteLabel(file.name)"
        @click="emit('remove', file)"
      >
        <Trash2 aria-hidden="true" />
      </UiButton>
    </li>
  </ul>
</template>
