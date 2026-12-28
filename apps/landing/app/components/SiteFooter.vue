<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import type { AppVersion } from '#ui/app-version'

// The footer of the UI library. A link without an address is not there.
const { t } = useI18n()
const links = useSiteLinks()
const year = new Date().getFullYear()

const own = computed(() =>
  oneOrNone(links.value.license).map((to) => ({ to, label: t('footer.licenseLink') })),
)

const { value, releaseNotesUrl } = useRuntimeConfig().public.version
// The canonical release link has no placeholder for static-server to remove.
// Keep the prerendered text until the browser has the operator's repository setting.
const mounted = ref(false)
onMounted(() => {
  mounted.value = true
})
const version = computed<AppVersion>(() => {
  if (!releaseNotesUrl) return { kind: 'build', value, label: t('footer.build', { product, value }) }
  return mounted.value && links.value.repository
    ? { kind: 'release', value, releaseNotesUrl, label: t('footer.release', { product, value }) }
    : { kind: 'release', value, label: t('footer.version', { product, value }) }
})
</script>

<template>
  <CustomSiteFooter
    :version="version"
    :copyright="t('footer.copyright', { product, year })"
    :repository-url="links.repository ?? ''"
    :docs-url="links.docs ?? ''"
    :imprint-url="links.imprint ?? ''"
    :privacy-url="links.privacy ?? ''"
    :repository-label="t('footer.github')"
    :docs-label="t('footer.docs')"
    :imprint-label="t('footer.imprint')"
    :privacy-label="t('footer.privacy')"
    :links-label="t('footer.label')"
    :legal-label="t('footer.legalLabel')"
    :links="own"
  >
    <span class="flex items-center gap-2 text-base font-semibold text-foreground">
      <BrandMark />
      {{ product }}
    </span>
    <p>{{ t('footer.license') }}</p>
  </CustomSiteFooter>
</template>
