<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Command } from '#ui/accounts'
import type { AccountPanel } from '../composables/useAccountPanel'

// The ways to sign in: provider, password, passkeys and the authenticator app.
const props = defineProps<{
  panel: AccountPanel
  method: 'password' | 'second-factor' | 'linked-sign-ins' | 'passkeys'
}>()
const { t } = useI18n()
const { state, labels } = props.panel
onBeforeUnmount(() => {
  if (state.selected) state.dismiss()
})
const methods = computed(() => state.snapshot?.methods)

const commands = (...actions: Command['action'][]) =>
  state.choices.filter((command) => actions.includes(command.action))
const groups = computed(() => {
  const on = methods.value
  if (!on) return []
  return [
    {
      id: 'linked-sign-ins',
      title: t('settings.security.provider'),
      text: on.identities.items.length ? '' : t('settings.security.noProvider'),
      items: on.identities.items.map((item) =>
        [item.provider?.display_name ?? labels.value.unknownProvider, item.email].filter(Boolean).join(' · '),
      ),
      commands: commands('link_oidc', 'unlink_oidc'),
    },
    {
      id: 'password',
      title: labels.value.password,
      text: on.password_set ? t('settings.security.passwordSet') : t('settings.security.noPassword'),
      items: [],
      commands: commands('change_password'),
    },
    ...(state.snapshot?.offered.passkey
      ? [
          {
            id: 'passkeys',
            title: t('settings.security.passkeys'),
            text: state.snapshot.passkeys.length ? '' : labels.value.emptyPasskeys,
            items: [],
            commands: commands('register_passkey', 'remove_passkey'),
          },
        ]
      : []),
    {
      id: 'second-factor',
      title: t('settings.security.totp'),
      text: on.totp_enabled
        ? `${labels.value.remaining}: ${on.recovery_codes_remaining}`
        : t('settings.security.noTotp'),
      items: [],
      commands: on.totp_enabled
        ? commands('regenerate_codes', 'disable_totp', 'setup_totp')
        : commands('setup_totp'),
    },
  ].filter((group) => group.id === props.method)
})
</script>

<template>
  <UiCard v-if="methods" data-ui-account-part="security">
    <UiCardHeader>
      <h2 class="leading-none font-semibold">{{ t('settings.security.title') }}</h2>
      <UiCardDescription>{{ t('settings.security.text') }}</UiCardDescription>
    </UiCardHeader>
    <UiCardContent class="flex flex-col gap-6">
      <section v-for="group in groups" :key="group.title" class="flex min-w-0 flex-col gap-2">
        <h3 class="text-sm font-medium">{{ group.title }}</h3>
        <p v-if="group.text" class="text-sm text-muted-foreground">{{ group.text }}</p>
        <ul v-if="group.items.length" class="text-sm">
          <li v-for="item in group.items" :key="item" class="break-all">{{ item }}</li>
        </ul>
        <CustomAccountActions
          :commands="group.commands"
          :labels="labels"
          :pending="state.pending"
          @choose="state.choose"
        />
      </section>
    </UiCardContent>
    <AccountDialog :panel="panel" />
  </UiCard>
</template>
