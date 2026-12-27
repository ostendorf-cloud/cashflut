<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { browserStorage, type LegalLocale } from '../legal/text'

// What the web app and the documentation store in the browser, for the slot of LegalLocalStorage. The placeholder comes
// in as a prop for the reason in PrivacySections.vue.
const props = defineProps<{
  locale: LegalLocale
  /** The setting privacy_push of the deployment. */
  push: string
}>()

const pushes = computed(() => (props.push ? [props.push] : []))
</script>

<template>
  <p>{{ browserStorage[locale].app }}</p>
  <p v-for="value in pushes" :key="value" :data-ss-any="value">{{ browserStorage[locale].push }}</p>
  <p>{{ browserStorage[locale].docs }}</p>
</template>
