<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The base path comes from the runtime config: the image builds with a placeholder and runs under a path.
const base = useRuntimeConfig().app.baseURL

useAppHead()
useHead({
  link: [
    { rel: 'icon', type: 'image/svg+xml', href: `${base}favicon.svg` },
    { rel: 'manifest', href: `${base}manifest.json` },
    { rel: 'apple-touch-icon', href: `${base}icons/apple-touch-icon.png` },
  ],
})
</script>

<template>
  <NuxtRouteAnnouncer />
  <NuxtLayout>
    <NuxtPage />
  </NuxtLayout>
  <!-- Outside the layouts: a message stays when the next page has another one. -->
  <UiToaster />
</template>
