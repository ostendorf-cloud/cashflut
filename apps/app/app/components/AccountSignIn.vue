<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { AccountLabels, AccountState } from '#ui/accounts'
import { product } from '../../shared/product'

defineProps<{ state: AccountState; labels: AccountLabels }>()
const { t } = useI18n()
</script>

<template>
  <CustomSignIn
    :state="state"
    :labels="labels"
    primary
    :heading="t('signIn.title')"
    :divider="t('signIn.divider')"
  >
    <template #logo>
      <span class="flex items-center gap-2 font-semibold"><BrandMark />{{ product }}</span>
    </template>
  </CustomSignIn>
</template>
