<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeMailLink, accountDeletionLabels } from '#ui/accounts'
definePageMeta({ layout: 'blank' })
const { t, locale } = useI18n()
const { $accounts } = useNuxtApp()
const session = useSessionStore()
const base = useAccountLabels()
const labels = computed(() => ({ ...base.value, accountDeletion: accountDeletionLabels[locale.value] }))
const link = await takeMailLink(useRouter(), 'deletion')
</script>
<template>
  <CustomAccountDeletionPage
    :config="$accounts"
    :link="link"
    :labels="labels"
    :consequences="t('settings.delete.loss')"
    @deleted="session.clear"
  />
</template>
