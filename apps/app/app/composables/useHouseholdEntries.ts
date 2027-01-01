// SPDX-License-Identifier: Elastic-2.0
import { useQuery, useMutation, useQueryCache } from '@pinia/colada'
import type { Schemas } from '@cashflut/api-client'

export function useHouseholdEntries() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const session = useSessionStore()
  const household = useHouseholdQuery()
  const { t } = useI18n()
  const choices = computed(() => [
    ...(household.data.value?.members ?? []).map((m) => ({ value: m.user_id, label: m.name || m.email })),
    ...(household.data.value?.people ?? []).map((p) => ({
      value: 'person:' + p.id,
      label: t('people.entry', { name: p.name }),
    })),
  ])
  const refresh = () =>
    Promise.all(
      [
        'household',
        'accounts',
        'transactions',
        'statistics',
        'contracts',
        'overview',
        'rules',
        'invitations',
        'budgets',
        'goals',
        'forecast',
        'recurring',
      ].map((root) => cache.invalidateQueries({ key: [root] })),
    )
  const add = useMutation({
    mutation: async (input: { id: string; name: string }) =>
      body(
        await $api.POST('/v1/households/{id}/people', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSuccess: refresh,
  })
  const edit = useMutation({
    mutation: async (input: { id: string; person_id: string; values: Schemas['HouseholdPersonInput'] }) =>
      body(
        await $api.PUT('/v1/households/{id}/people/{person_id}', {
          params: { path: { id: input.id, person_id: input.person_id } },
          body: input.values,
        }),
      ),
    onSuccess: refresh,
  })
  const remove = useMutation({
    mutation: async (input: {
      id: string
      person_id: string
      values: Schemas['RemoveHouseholdPersonInput']
    }) =>
      body(
        await $api.POST('/v1/households/{id}/people/{person_id}/remove', {
          params: { path: { id: input.id, person_id: input.person_id } },
          body: input.values,
        }),
      ),
    onSuccess: refresh,
  })
  const picture = useMutation({
    mutation: async (input: { id: string; file?: File }) => {
      const params = { path: { id: input.id } }
      const file = input.file
      if (file)
        await $api.PUT('/v1/household-people/{id}/picture', {
          params,
          body: { file: '' },
          bodySerializer: () => uploadForm(file, {}),
        })
      else await $api.DELETE('/v1/household-people/{id}/picture', { params })
    },
    onSuccess: refresh,
  })
  return { add, edit, remove, picture, choices, household, session }
}

export function useComparison(id: () => string, month: () => string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['statistics', 'comparison', id(), month()],
    enabled: () => !!id() && /^\d{4}-(0[1-9]|1[0-2])$/.test(month()),
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/households/{id}/comparison', {
          params: { path: { id: id() }, query: { month: month(), reporting: 'EUR' } },
          signal,
        }),
      ),
  })
}

/** A percentage describes the whole comparison only if all shared accounts agree. */
export function commonShare(accounts: Schemas['Account'][], line: Schemas['HouseholdComparison']) {
  const shares = accounts.map((account) =>
    line.user_id
      ? account.shares.find((s) => s.user_id === line.user_id)?.percent
      : (account.person_shares?.find((s) => s.person_id === line.person_id)?.percent ?? '0'),
  )
  const first = shares[0]
  return first && shares.every((s) => s && sameAmount(first, s)) ? first : undefined
}
