<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// A page without a sidebar: no bar at the top. Language and color mode float small at the top right.
useFocusMainHeading()
</script>

<template>
  <div class="min-h-dvh">
    <SkipLink />
    <div class="fixed top-3 right-3 z-50 flex items-center gap-1 sm:top-4 sm:right-4">
      <HeaderControls />
    </div>
    <main
      id="main"
      tabindex="-1"
      class="w-full p-4 pt-20 outline-none md:pt-28"
      :class="[
        '@max-xs/page-frame:[&_[data-slot=button]]:h-auto @max-xs/page-frame:[&_[data-slot=button]]:min-h-11',
        '@max-xs/page-frame:[&_[data-slot=button]]:max-w-full @max-xs/page-frame:[&_[data-slot=button]]:whitespace-normal',
      ]"
    >
      <slot />
    </main>
  </div>
</template>
