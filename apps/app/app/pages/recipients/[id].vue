<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const route = useRoute()
const id = computed(() => String(route.params.id))
</script>
<template><RecipientPage :id="id" :key="id" /></template>
