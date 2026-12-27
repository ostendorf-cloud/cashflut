// SPDX-License-Identifier: Elastic-2.0

import { storeLocale } from '#ui/locale'

/** The language and the color mode of the person, for the places that offer them. */
export const colorModes = ['light', 'dark', 'system'] as const
export type ColorMode = (typeof colorModes)[number]

export function useAppearance() {
  const { locale, locales, setLocale } = useI18n()
  const colorMode = useColorMode()

  const languages = computed(() =>
    locales.value.map((item) => ({ code: item.code, name: item.name ?? item.code })),
  )
  const language = computed({
    get: () => locale.value as string,
    set: (code: string) => {
      storeLocale(code)
      void setLocale(code as typeof locale.value)
    },
  })
  const languageName = computed(
    () => languages.value.find((item) => item.code === locale.value)?.name ?? locale.value,
  )

  const mode = computed<ColorMode>({
    get: () =>
      colorModes.includes(colorMode.preference as ColorMode) ? (colorMode.preference as ColorMode) : 'system',
    set: (value) => {
      colorMode.preference = value
      // The UI library updates this attribute, which picks the icon of its theme switch, only while
      // the switch is on the page, and the pages with the sidebar have none. Without this line the
      // sign-in page shows the old icon after a choice in the account menu.
      document.documentElement.dataset.themePreference = value
    },
  })
  return { languages, language, languageName, mode }
}
