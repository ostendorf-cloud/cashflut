<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { ArrowRight } from '@lucide/vue'

const { t } = useI18n()
const links = useSiteLinks()
</script>

<template>
  <section class="hero px-4 pt-14 pb-16 sm:px-6 sm:pt-24 sm:pb-28">
    <HeroBackdrop />
    <div class="mx-auto max-w-3xl text-center">
      <p class="text-sm font-medium text-primary">{{ t('hero.eyebrow') }}</p>
      <h1 class="mt-4 text-3xl font-semibold tracking-tighter text-balance sm:text-5xl lg:text-6xl">
        {{ t('hero.title') }}
      </h1>
      <p class="mx-auto mt-6 max-w-2xl text-lg text-muted-foreground text-pretty sm:text-xl">
        {{ t('hero.lead', { product }) }}
      </p>
      <RunSwitch class="mt-8 text-left" />
      <!-- Lists, not v-if: see oneOrNone. The elements around them stay. -->
      <div class="mt-8 flex flex-wrap items-center justify-center gap-3">
        <UiButton v-for="href in oneOrNone(links.docs)" :key="href" as-child size="lg">
          <a :href="href" :data-ss-any="href">{{ t('hero.docs') }}<ArrowRight aria-hidden="true" /></a>
        </UiButton>
        <UiButton
          v-for="href in oneOrNone(links.repository)"
          :key="href"
          as-child
          size="lg"
          variant="outline"
          class="bg-background/70"
        >
          <a :href="href" :data-ss-any="href"><GithubMark />{{ t('hero.source') }}</a>
        </UiButton>
      </div>
      <div>
        <p
          v-for="href in oneOrNone(links.app)"
          :key="href"
          :data-ss-any="href"
          class="mt-4 text-sm text-muted-foreground"
        >
          <a :href="href" class="underline underline-offset-4">{{ t('hero.appLink') }}</a>.
          {{ t('hero.appNote') }}
        </p>
      </div>
    </div>
    <AppScreenshot class="mx-auto mt-14 max-w-5xl" />
  </section>
</template>
