// SPDX-License-Identifier: Elastic-2.0
export function useModelDisclosure() {
  const { t } = useI18n()
  return computed(() => ({
    sent: {
      label: t('settings.ai.sent'),
      items: [t('settings.ai.payments'), t('settings.ai.queries')],
    },
    replaced: { label: t('settings.ai.masked'), items: [t('settings.ai.identifiers')] },
    never: { label: t('settings.ai.never'), items: [t('settings.ai.credentials')] },
  }))
}
