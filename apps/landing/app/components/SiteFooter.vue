<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// The footer of the UI library. A link without an address is not there.
const { t } = useI18n()
const links = useSiteLinks()
const year = new Date().getFullYear()

const own = computed(() =>
  oneOrNone(links.value.license).map((to) => ({ to, label: t('footer.licenseLink') })),
)
</script>

<template>
  <CustomSiteFooter
    :copyright="t('footer.copyright', { year })"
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
      {{ t('app.name') }}
    </span>
    <p>{{ t('footer.license') }}</p>
  </CustomSiteFooter>
</template>
