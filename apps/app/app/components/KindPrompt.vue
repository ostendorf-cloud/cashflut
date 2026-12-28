<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Account, AccountKind } from '@cashflut/api-client'

// Asks the manager for the kind of an account that the bank does not describe clearly. Saving the
// suggested kind is an answer too.
const props = defineProps<{ account: Account }>()
const { t } = useI18n()
const notify = useNotify()
const { updateAccount } = useMutations()
const titleId = useId()

const kind = ref<string>(props.account.kind)
const kinds = useAccountKinds(() => props.account)

async function confirm() {
  try {
    await updateAccount.mutateAsync({ id: props.account.id, changes: { kind: kind.value as AccountKind } })
    notify.success(t('account.edit.saved'))
  } catch (error) {
    notify.failure(error)
  }
}
</script>

<template>
  <section :aria-labelledby="titleId" class="flex flex-col gap-3 rounded-lg border bg-card p-4">
    <div class="flex flex-col gap-1">
      <h3 :id="titleId" class="font-semibold break-words">
        {{ t('account.kindPrompt.title', { name: account.name }) }}
      </h3>
      <p class="text-sm text-muted-foreground">{{ t('account.kindPrompt.text') }}</p>
    </div>
    <form class="flex flex-col items-start gap-3" @submit.prevent="confirm">
      <SelectField
        v-model="kind"
        class="max-w-sm"
        :label="t('account.details.kind')"
        :options="kinds"
        :hint="account.iban ? t('account.edit.iban') : undefined"
      />
      <UiButton type="submit" class="max-md:h-11" :disabled="updateAccount.isLoading.value">
        {{ t('account.kindPrompt.confirm') }}
      </UiButton>
    </form>
  </section>
</template>
