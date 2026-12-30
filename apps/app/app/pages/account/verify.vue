<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { takeMailLink, accountClient } from '#ui/accounts'
definePageMeta({ layout: 'blank' })
const { t } = useI18n()
useHead({ title: () => t('settings.delete.confirm') })
const localePath = useLocalePath()
const { $accounts } = useNuxtApp()
const link = await takeMailLink(useRouter(), 'confirmEmail')
const phase = ref(link ? 'ready' : 'invalid')
async function confirm() {
  if (!link || !['ready', 'failed'].includes(phase.value)) return
  phase.value = 'pending'
  try {
    await accountClient($accounts).POST('/v1/email-confirmations/confirm', {
      params: { header: { Origin: location.origin } },
      body: { token: link.token },
    })
    phase.value = 'verified'
  } catch (error) {
    phase.value =
      error instanceof Error && 'status' in error && [400, 404, 410].includes(Number(error.status))
        ? 'invalid'
        : 'failed'
  }
}
</script>
<template>
  <CustomPageFrame kind="reading">
    <section class="space-y-4">
      <h1 tabindex="-1" class="text-xl font-semibold">{{ t('settings.delete.confirm') }}</h1>
      <p role="status">
        {{
          phase === 'verified'
            ? t('settings.delete.verified')
            : phase === 'invalid'
              ? t('settings.delete.invalid')
              : phase === 'failed'
                ? t('security.error')
                : t('settings.delete.verify')
        }}
      </p>
      <UiButton v-if="phase === 'ready'" @click="confirm">{{ t('settings.delete.confirm') }}</UiButton>
      <UiButton v-else-if="phase === 'failed'" @click="confirm">{{ t('security.retry') }}</UiButton>
      <NuxtLink
        v-if="phase === 'verified'"
        class="underline"
        :to="localePath({ path: '/account', query: { panel: 'delete' } })"
        >{{ t('settings.account.title') }}</NuxtLink
      >
    </section>
  </CustomPageFrame>
</template>
