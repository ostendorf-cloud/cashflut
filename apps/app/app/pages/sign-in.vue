<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { KeyRound, LogIn } from '@lucide/vue'
import type { Command } from '#ui/accounts'

definePageMeta({ layout: 'blank' })

const { t, locale } = useI18n()
const localePath = useLocalePath()
const session = useSessionStore()
useHead({ title: () => t('signIn.title') })

const panel = useAccountPanel(localePath('/'))
const { state, labels } = panel
watch(locale, keepReturnLocale, { immediate: true })

const byAction = (action: Command['action']) => state.choices.filter((command) => command.action === action)
const providers = computed(() => byAction('provider'))
const passkey = computed(() => byAction('passkey'))
const password = computed(() => byAction('login'))

/** Goes to the provider or asks for the passkey at once. */
function start(command: Command) {
  state.choose(command)
  void state.submit({})
}

watch(
  () => !state.pending && !!state.snapshot?.account,
  async (signedIn) => {
    if (!signedIn) return
    session.clear()
    await navigateTo(localePath('/'))
  },
)
</script>

<template>
  <section class="flex flex-col gap-6">
    <h1 tabindex="-1" class="text-xl font-semibold outline-none">{{ t('signIn.title') }}</h1>
    <p class="text-muted-foreground">{{ t('signIn.text') }}</p>
    <p role="status" class="text-sm empty:hidden">{{ state.selected ? '' : state.message }}</p>
    <div>
      <UiButton v-if="!state.snapshot && !state.pending" class="max-md:h-11" @click="state.reload">
        {{ labels.retry }}
      </UiButton>
    </div>
    <div v-if="state.snapshot" class="flex flex-col gap-3">
      <UiButton
        v-for="command in providers"
        :key="command.target"
        class="h-auto min-h-11 whitespace-normal md:min-h-9"
        :disabled="state.pending"
        @click="start(command)"
      >
        <LogIn aria-hidden="true" />
        {{ t('signIn.provider', { name: command.detail ?? '' }) }}
      </UiButton>
      <UiButton
        v-for="command in passkey"
        :key="command.action"
        variant="outline"
        class="max-md:h-11"
        :disabled="state.pending"
        @click="start(command)"
      >
        <KeyRound aria-hidden="true" />
        {{ labels.passkey }}
      </UiButton>
      <UiButton
        v-for="command in password"
        :key="command.action"
        variant="outline"
        class="max-md:h-11"
        :disabled="state.pending"
        @click="state.choose(command)"
      >
        {{ labels.login }}
      </UiButton>
    </div>
    <p class="text-sm text-muted-foreground">{{ t('signIn.first') }}</p>
    <LegalLinks />
    <AccountDialog :panel="panel" />
  </section>
</template>
