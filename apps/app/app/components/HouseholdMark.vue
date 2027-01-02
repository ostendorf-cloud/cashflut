<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Schemas } from '@cashflut/api-client'

defineProps<{ identity: string; name: string; person?: Schemas['HouseholdPerson'] }>()
const { $settings } = useNuxtApp()
</script>
<template>
  <CustomMark
    class="rounded-full!"
    :initials="name.slice(0, 1)"
    :color-key="identity"
    :tone="person?.color === 'orange' ? 'amber' : (person?.color ?? reportTone(identity))"
    :logo="
      person?.picture_id
        ? `${$settings.api_url}/v1/household-person-pictures/${person.picture_id}/content`
        : undefined
    "
  />
</template>
