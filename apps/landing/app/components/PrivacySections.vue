<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { modelProviderWords, privacySections, type LegalLocale, type PrivacySection } from '../legal/text'

// The own sections of the privacy page. The placeholders come in as props: a build could fold a
// condition on a constant, and an empty setting would then no longer remove its section in the browser.
const props = defineProps<{
  locale: LegalLocale
  /** The setting privacy_file_store of the deployment. */
  files: string
  /** The setting privacy_push of the deployment. */
  push: string
  /** The setting model_provider_name of the deployment. Empty leaves the section on the model out. */
  model: string
  /** The setting model_provider_country of the deployment. */
  modelCountry: string
}>()

const words = computed(() => modelProviderWords[props.locale])
const countries = computed(() => (props.modelCountry ? [props.modelCountry] : []))

const sections = computed(() =>
  privacySections[props.locale].map((section) => ({ section, on: setting(section) })),
)

// One item or none, and not v-if: static-server removes the element when the variable is empty, and
// the page it sends then agrees with the page the browser renders. A section without a feature has
// no attribute.
function setting(section: PrivacySection): (string | undefined)[] {
  if (!section.feature) return [undefined]
  const value = props[section.feature]
  return value ? [value] : []
}
</script>

<template>
  <div :lang="locale" class="flex flex-col gap-8">
    <template v-for="{ section, on } in sections" :key="section.id">
      <section
        v-for="value in on"
        :id="section.id"
        :key="value ?? section.id"
        :data-ss-any="value"
        class="flex flex-col gap-3"
      >
        <h2 class="text-xl font-semibold">{{ section.title }}</h2>
        <p v-for="paragraph in section.paragraphs" :key="paragraph">{{ paragraph }}</p>
        <p v-if="section.feature === 'model'" data-model-provider>
          {{ words.provider }} {{ value }}.
          <span v-for="item in countries" :key="item" :data-ss-any="item"
            >{{ words.country }} {{ item }}.</span
          >
        </p>
      </section>
    </template>
  </div>
</template>
