<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import {
  cloudflarePlaceholder,
  hetznerDatabaseBackupDaysPlaceholder,
  hetznerFileBackupDaysPlaceholder,
  hetznerFileLockDaysPlaceholder,
  hetznerHostingPlaceholder,
  hetznerMailPlaceholder,
  operatorPlaceholders,
  selfHostingPlaceholder,
} from '#ui/operator'
import {
  fileStorePlaceholder,
  localizedModelCountry,
  modelProviderCountryPlaceholder,
  modelProviderPlaceholder,
  pushPlaceholder,
} from '../legal/features'

// The shared blocks of the UI library with the sections on the web app between them. The settings of
// the running image choose the blocks and the sections.
const { t, locale } = useI18n()
const switchLocalePath = useSwitchLocalePath()

useLegalHead('/privacy', () => ({
  title: t('privacy.title'),
  description: t('privacy.description', { product }),
}))
</script>

<template>
  <CustomLegalPage
    :title="t('privacy.title')"
    :locale="locale"
    :operator="operatorPlaceholders"
    :missing-label="t('legal.missing')"
    :german-to="switchLocalePath('de-DE')"
  >
    <LegalHosting
      :locale="locale"
      :self-hosting="selfHostingPlaceholder"
      :hetzner-hosting="hetznerHostingPlaceholder"
    />
    <LegalCloudflare :locale="locale" :cloudflare="cloudflarePlaceholder" />
    <LegalCopies
      :locale="locale"
      :database-backup-days="hetznerDatabaseBackupDaysPlaceholder"
      :file-backup-days="hetznerFileBackupDaysPlaceholder"
      :file-lock-days="hetznerFileLockDaysPlaceholder"
      :files="t('privacy.files')"
    />
    <LegalController :locale="locale" :operator="operatorPlaceholders" />
    <LegalRights :locale="locale" />
    <LegalEncryption :locale="locale" :cloudflare="cloudflarePlaceholder" />
    <PrivacySections
      :locale="locale"
      :files="fileStorePlaceholder"
      :push="pushPlaceholder"
      :model="modelProviderPlaceholder"
      :model-country="modelProviderCountryPlaceholder"
      :localized-country="localizedModelCountry[locale]"
    />
    <LegalLocalStorage :locale="locale">
      <PrivacyStorage :locale="locale" :push="pushPlaceholder" />
    </LegalLocalStorage>
    <LegalServerLogs
      :locale="locale"
      :self-hosting="selfHostingPlaceholder"
      :hetzner-hosting="hetznerHostingPlaceholder"
    />
    <LegalContact :locale="locale" :hetzner-mail="hetznerMailPlaceholder" />
  </CustomLegalPage>
</template>
