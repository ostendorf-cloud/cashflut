// SPDX-License-Identifier: Elastic-2.0

import { browserColor } from '@cashflut/theme/browser'

/** Language and title of the document. app.vue and error.vue both call it, because Nuxt shows only one of them. */
export function useAppHead() {
  const { locale, t } = useI18n()
  const mode = useColorMode()
  useHead({
    meta: [{ name: 'theme-color', content: () => browserColor(mode.value) }],
    htmlAttrs: { lang: locale },
    titleTemplate: (title) => (title ? `${title} - ${t('app.name')}` : t('app.name')),
  })
}
