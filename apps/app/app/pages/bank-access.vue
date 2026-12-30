<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { CircleAlert, CircleCheck } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const now = useNow()
const addOpen = ref(false)

function focusAddAccount(event: Event) {
  event.preventDefault()
  document.getElementById('add-account')?.focus()
}

useHead({ title: () => t('banks.title') })

const applications = useApplicationsQuery()
const connections = useConnectionsQuery()
const session = useSessionStore()
const accounts = useAccountsQuery()
// The accounts whose kind the bank left open. They show as soon as a consent brought them.
const unclear = computed(() =>
  (accounts.data.value?.items ?? []).filter(
    (item) => item.kind_confirmation_needed && item.managed_by.user_id === session.me?.id,
  ),
)
const selected = ref('')
const adding = ref(false)
const accesses = computed(() => applications.data.value?.items ?? [])
const application = computed(() =>
  accesses.value.length === 1 ? accesses.value[0] : accesses.value.find((item) => item.id === selected.value),
)
const rows = computed(() => connections.data.value?.items ?? [])

const status = computed<ViewStatus>(() => {
  if (applications.data.value && connections.data.value) return 'content'
  const states = [applications.status.value, connections.status.value]
  return states.includes('error') ? 'error' : 'loading'
})
const error = computed(() => applications.error.value ?? connections.error.value)
function retry() {
  void applications.refetch()
  void connections.refetch()
}

// The return from the bank says in the address how the consent went.
const result = computed(() => parseConsentResult(route.query.result))
function dismiss() {
  const query = { ...route.query }
  delete query.result
  void router.replace({ query })
}
</script>

<template>
  <ViewFrame
    :title="t('banks.title')"
    :description="t('banks.description', { product })"
    :status="status"
    :error="error"
    empty-title=""
    empty-text=""
    @retry="retry"
  >
    <template #banner>
      <UiAlert
        v-if="result"
        :variant="result === 'connected' ? 'default' : 'destructive'"
        :role="result === 'connected' ? 'status' : 'alert'"
      >
        <CircleCheck v-if="result === 'connected'" aria-hidden="true" />
        <CircleAlert v-else aria-hidden="true" />
        <UiAlertTitle>{{ t(`consentResult.${result}.title`) }}</UiAlertTitle>
        <UiAlertDescription>
          <p>{{ t(`consentResult.${result}.text`) }}</p>
          <UiButton variant="outline" size="sm" class="mt-3 max-md:h-11" @click="dismiss">
            {{ t('consentResult.dismiss') }}
          </UiButton>
        </UiAlertDescription>
      </UiAlert>
    </template>

    <div v-if="applications.data.value" class="flex min-w-0 flex-col gap-6">
      <section v-if="unclear.length > 0" aria-labelledby="unclear-title" class="flex flex-col gap-3">
        <h2 id="unclear-title" class="font-semibold">{{ t('account.kindPrompt.section') }}</h2>
        <KindPrompt v-for="item in unclear" :key="item.id" :account="item" />
      </section>
      <section v-if="accesses.length > 1" class="flex flex-col items-start gap-3">
        <h2 class="font-semibold">{{ t('banks.application.choose') }}</h2>
        <UiButton
          v-for="access in accesses"
          :key="access.id"
          :variant="application?.id === access.id ? 'default' : 'outline'"
          :aria-pressed="application?.id === access.id"
          @click="selected = access.id"
        >
          {{ access.name }} · {{ t('banks.application.count', access.connection_count) }}
        </UiButton>
      </section>
      <BankApplicationSection
        v-if="application"
        :key="application.id"
        :application="application"
        :redirect-url="applications.data.value.redirect_url"
      />
      <UiButton
        v-if="accesses.length"
        class="self-start"
        variant="outline"
        :aria-expanded="adding"
        @click="adding = !adding"
        >{{ t('banks.application.another') }}</UiButton
      >
      <BankApplicationSection
        v-if="!accesses.length || adding"
        :application="null"
        :redirect-url="applications.data.value.redirect_url"
        @saved="adding = false"
      />
      <section v-if="application || rows.length > 0" aria-labelledby="connections-title">
        <h2 id="connections-title" class="mb-2 font-semibold">{{ t('banks.connections.title') }}</h2>
        <p v-if="rows.length === 0" class="text-sm text-muted-foreground">
          {{ t('banks.connections.empty') }}
        </p>
        <template v-else>
          <ul class="divide-y rounded-lg border bg-card">
            <ConnectionCard v-for="item in rows" :key="item.id" :connection="item" :now="now" />
          </ul>
          <div class="mt-4 flex flex-col items-start gap-2">
            <h3 class="font-semibold">{{ t('banks.connections.missingTitle') }}</h3>
            <p class="text-sm text-muted-foreground">
              {{ t('banks.connections.restricted') }}
            </p>
            <p v-if="rows.some((row) => row.state === 'pending')" class="text-sm text-muted-foreground">
              {{ t('banks.connections.firstConsent', { give: t('banks.connections.give') }) }}
            </p>
            <p v-if="rows.some((row) => row.state !== 'pending')" class="text-sm text-muted-foreground">
              {{ t('banks.connections.linkedAccount', { renew: t('banks.connections.renew') }) }}
            </p>
            <p class="text-sm text-muted-foreground">{{ t('banks.connections.manual') }}</p>
            <UiButton id="add-account" variant="outline" class="max-md:h-11" @click="addOpen = true">
              {{ t('accounts.add.action') }}
            </UiButton>
            <AddAccount v-model:open="addOpen" @close-auto-focus="focusAddAccount" />
          </div>
        </template>
      </section>
      <AddConnection v-if="application" :key="application.id" :registration="application.id" />
      <DepotSection :now="now" />
    </div>
  </ViewFrame>
</template>
