// SPDX-License-Identifier: Elastic-2.0

/** Language and title of the document. app.vue and error.vue both call it, because Nuxt shows only one of them. */
export function useAppHead() {
  const { locale, t } = useI18n()
  useHead({
    htmlAttrs: { lang: locale },
    titleTemplate: (title) => (title ? `${title} - ${t('app.name')}` : t('app.name')),
  })
}
