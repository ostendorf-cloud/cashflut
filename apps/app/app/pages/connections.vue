<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { product } from '../../shared/product'

import { CircleAlert, CircleCheck } from '@lucide/vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const now = useNow()
const addOpen = ref(false)
const flow = ref<'bank' | 'depot'>()
function startFlow(next: 'bank' | 'depot') {
  flow.value = flow.value === next ? undefined : next
  managing.value = ''
  adding.value = false
}
const managing = ref('')
const depotData = useDepotsQuery()
const management = useConnectedAccountsQuery()
const detached = computed(
  () => management.data.value?.items.filter((row) => !row.connection_id && !row.enabled) ?? [],
)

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
function selectAccess(id: string) {
  selected.value = id
  managing.value = managing.value === id ? '' : id
}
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
      <div v-if="rows.length" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        <ConnectionCard
          v-for="item in rows"
          :key="item.id"
          :connection="item"
          :access="accesses.find((a) => a.id === item.bank_application_id)?.name ?? 'Enable Banking'"
          :now="now"
        />
      </div>
      <DepotSection :now="now" />
      <ConnectedAccounts v-if="detached.length" :rows="detached" />
      <h2 class="font-semibold">{{ t('links.add') }}</h2>
      <div class="grid gap-4 md:grid-cols-3">
        <CustomAddTile :title="t('links.bank')" description="Enable Banking" @open="startFlow('bank')" />
        <CustomAddTile :title="t('links.depot')" description="Parqet" @open="startFlow('depot')" />
        <CustomAddTile
          id="add-account"
          :title="t('accounts.add.action')"
          :description="t('links.manual')"
          @open="addOpen = true"
        />
      </div>
      <AddAccount v-model:open="addOpen" @close-auto-focus="focusAddAccount" />
      <DepotSetup
        v-if="flow === 'depot' && depotData.data.value"
        :redirect-url="depotData.data.value.redirect_url"
        :another="false"
      />
      <section v-if="flow === 'bank'" class="space-y-4">
        <p v-if="accesses.length > 1" class="font-medium">{{ t('banks.application.choose') }}</p>
        <AddConnection v-if="application" :key="application.id" :registration="application.id" />
        <p>{{ t('banks.connections.restricted') }}</p>
        <p>{{ t('banks.connections.manual') }}</p>
      </section>
      <section v-if="accesses.length || adding || flow === 'bank'" class="space-y-3">
        <h2 class="font-semibold">{{ t('links.accesses') }}</h2>
        <div
          v-for="access in accesses"
          :key="access.id"
          class="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card p-4"
        >
          <span>{{ access.name }} · {{ t('banks.application.count', access.connection_count) }}</span>
          <div class="flex gap-2">
            <UiButton
              v-if="flow === 'bank' && accesses.length > 1"
              :aria-pressed="selected === access.id"
              @click="selected = access.id"
              >{{ t('links.use') }}</UiButton><UiButton variant="outline" @click="selectAccess(access.id)">{{
              t('links.manage')
            }}</UiButton>
          </div>
        </div>
        <BankApplicationSection
          v-if="managing && application && managing === application.id"
          :key="application.id"
          :application="application"
          :redirect-url="applications.data.value.redirect_url"
        />
        <UiButton
          v-if="accesses.length"
          variant="outline"
          :aria-expanded="adding"
          @click="adding = !adding"
          >{{ t('banks.application.another') }}</UiButton
        >
        <BankApplicationSection
          v-if="adding || (!accesses.length && flow === 'bank')"
          :application="null"
          :redirect-url="applications.data.value.redirect_url"
          @saved="adding = false"
        />
      </section>
    </div>
  </ViewFrame>
</template>
