<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
// Language and color mode for a page without the shell, with the switches of the UI library.
const { t } = useI18n()
const { languages, language, languageName } = useAppearance()
</script>

<template>
  <CustomHeaderControls
    v-model="language"
    :locales="languages"
    :language-label="t('preferences.languageNow', { name: languageName })"
    :theme-label="t('preferences.theme')"
    :light-label="t('theme.light')"
    :dark-label="t('theme.dark')"
    :system-label="t('theme.system')"
  />
</template>
