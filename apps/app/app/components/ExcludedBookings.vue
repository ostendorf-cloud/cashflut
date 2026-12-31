<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
defineProps<{ count?: number }>()
const { t } = useI18n()
</script>

<template>
  <p v-if="count" class="text-sm text-muted-foreground" role="status">
    {{ t('rates.excluded', count) }}
  </p>
</template>
