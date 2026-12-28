<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const links = useSiteLinks()

const helm = [
  'helm install cashflut oci://ghcr.io/ostendorf-cloud/charts/cashflut --version <version> \\',
  '  --namespace cashflut --values values.yaml --wait',
].join('\n')
// The note of a way may end in a link to the page of the documentation that goes on from it.
const ways = computed(
  () =>
    [
      {
        value: 'docker',
        label: 'run.docker',
        note: 'run.composeNote',
        more: links.value.start,
        moreLabel: 'run.trialLink',
      },
      {
        value: 'podman',
        label: 'run.podman',
        note: 'run.composeNote',
        more: links.value.start,
        moreLabel: 'run.trialLink',
      },
      {
        value: 'helm',
        label: 'run.helm',
        note: 'run.helmNote',
        more: links.value.install,
        moreLabel: 'run.helmLink',
      },
    ] as const,
)
</script>

<template>
  <UiTabs default-value="docker">
    <UiTabsList :aria-label="t('run.label')" class="mx-auto">
      <UiTabsTrigger v-for="way in ways" :key="way.value" :value="way.value" class="px-4">
        {{ t(way.label) }}
      </UiTabsTrigger>
    </UiTabsList>
    <UiTabsContent v-for="way in ways" :key="way.value" :value="way.value">
      <pre
        v-if="way.value === 'helm'"
        tabindex="0"
        class="overflow-x-auto rounded-lg border bg-card p-4 font-mono text-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 sm:text-sm"
      ><code>{{ helm }}</code></pre>
      <p class="mt-2 text-center text-sm text-muted-foreground">
        {{ t(way.note) }}
        <span>
          <a
            v-for="href in oneOrNone(way.more)"
            :key="href"
            :href="href"
            :data-ss-any="href"
            class="underline underline-offset-4"
            >{{ t(way.moreLabel) }}</a
          >
        </span>
      </p>
    </UiTabsContent>
  </UiTabs>
</template>
