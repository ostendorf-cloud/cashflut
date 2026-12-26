<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The two ways to run Cashflut that exist, with the commands of the documentation. The switch does
// not remember a choice: the page stores nothing that the privacy page would have to name.
const { t } = useI18n()
const links = useSiteLinks()

const commands = computed(() => {
  const clone = links.value.repository ? [`git clone ${links.value.repository}`, 'cd cashflut'] : []
  return {
    compose: [...clone, 'mise trust', 'mise install', 'mise exec -- task up'].join('\n'),
    helm: [
      'helm install cashflut oci://ghcr.io/ostendorf-cloud/charts/cashflut --version <version> \\',
      '  --namespace cashflut --values values.yaml --wait',
    ].join('\n'),
  }
})
// The note of a way may end in a link to the page of the documentation that goes on from it.
const ways = computed(
  () =>
    [
      { value: 'compose', label: 'run.compose', note: 'run.composeNote', more: null, moreLabel: '' },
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
  <UiTabs default-value="compose">
    <UiTabsList :aria-label="t('run.label')" class="mx-auto">
      <UiTabsTrigger v-for="way in ways" :key="way.value" :value="way.value" class="px-4">
        {{ t(way.label) }}
      </UiTabsTrigger>
    </UiTabsList>
    <UiTabsContent v-for="way in ways" :key="way.value" :value="way.value">
      <pre
        tabindex="0"
        class="overflow-x-auto rounded-lg border bg-card p-4 font-mono text-xs outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 sm:text-sm"
      ><code>{{ commands[way.value] }}</code></pre>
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
