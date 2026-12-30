<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../../shared/product'
import { takeMailLink, accountDeletionLabels } from '#ui/accounts'
definePageMeta({ layout: 'blank' })
const { t, locale } = useI18n()
const { $accounts } = useNuxtApp()
useHead({ title: () => t('settings.delete.action') })
const session = useSessionStore()
const base = useAccountLabels()
const labels = computed(() => ({ ...base.value, accountDeletion: accountDeletionLabels[locale.value] }))
const link = await takeMailLink(useRouter(), 'deletion')
</script>
<template>
  <CustomPageFrame kind="reading">
    <CustomAccountDeletionPage
      :config="$accounts"
      :link="link"
      :labels="labels"
      :consequences="t('settings.delete.loss', { product })"
      @deleted="session.clear"
    />
  </CustomPageFrame>
</template>
