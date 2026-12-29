<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { encode } from 'uqr'

// A QR code as an SVG of squares. It keeps a white ground and black squares in every color mode,
// because a scanner needs the contrast.
const props = defineProps<{ value: string; label: string }>()

const border = 2
const matrix = computed(() => encode(props.value, { ecc: 'M', border: 0 }).data)
const size = computed(() => matrix.value.length + border * 2)
const squares = computed(() =>
  matrix.value.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [`M${x} ${y}h1v1h-1z`] : []))).join(''),
)
</script>

<template>
  <svg
    role="img"
    :aria-label="label"
    :viewBox="`${-border} ${-border} ${size} ${size}`"
    class="size-48 max-w-full rounded-md border bg-white"
    shape-rendering="crispEdges"
  >
    <path :d="squares" class="fill-black" />
  </svg>
</template>
