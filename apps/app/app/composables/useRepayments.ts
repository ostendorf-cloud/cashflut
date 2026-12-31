// SPDX-License-Identifier: Elastic-2.0

import type { Schemas } from '@cashflut/api-client'
import { useInfiniteQuery, useMutation, useQuery, useQueryCache } from '@pinia/colada'

type Action =
  | { kind: 'allocate'; input: Schemas['RepaymentInput'] }
  | { kind: 'confirm'; input: Schemas['RepaymentProposal'] }
  | { kind: 'expect'; id: string; input: Schemas['RepaymentExpectationInput'] }
  | { kind: 'undo'; id: string }
  | { kind: 'rule'; input: Schemas['RepaymentRule'] }
  | { kind: 'payer'; input: Schemas['RepaymentPayer'] }

export function useRepaymentAction() {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const notify = useNotify()
  const { t } = useI18n()
  const mutation = useMutation({
    mutation: async (action: Action) => {
      switch (action.kind) {
        case 'allocate':
          await $api.POST('/v1/repayments', { body: action.input })
          break
        case 'confirm':
          await $api.POST('/v1/repayment-suggestions/confirm', { body: action.input })
          break
        case 'expect':
          await $api.PUT('/v1/transactions/{id}/repayment-expectation', {
            params: { path: { id: action.id } },
            body: action.input,
          })
          break
        case 'undo':
          await $api.DELETE('/v1/repayments/{id}', { params: { path: { id: action.id } } })
          break
        case 'rule':
          await $api.PUT('/v1/repayment-rules', { body: action.input })
          break
        case 'payer':
          await $api.PUT('/v1/repayment-payers', { body: action.input })
          break
      }
    },
    onSettled: async () => {
      await Promise.all(
        ['transactions', 'statistics', 'tax', 'budgets', 'projects'].map((root) =>
          cache.invalidateQueries({ key: [root] }),
        ),
      )
    },
    onSuccess: () => notify.success(t('repayment.saved')),
  })
  const textOf = useErrorText()
  const failure = ref('')
  async function save(action: Action) {
    failure.value = ''
    try {
      await mutation.mutateAsync(action)
      return true
    } catch (error) {
      failure.value = textOf(error)
      return false
    }
  }
  return { save, failure, busy: mutation.isLoading }
}

export function useRepaymentPreview() {
  const { $api } = useNuxtApp()
  return useMutation({
    mutation: async (input: Schemas['RepaymentRule']) =>
      body(await $api.POST('/v1/repayment-rules/preview', { body: input })),
  })
}

export function useRepaymentBooking(id: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['transactions', 'repayment', id],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/transactions/{id}', { params: { path: { id } }, signal })),
  })
}

export function useRepaymentLists() {
  const { $api } = useNuxtApp()
  const open = useInfiniteQuery({
    key: ['transactions', 'open'],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/open-purchases', {
          params: { query: { reporting: 'EUR', cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (last) => last.next_cursor,
  })
  const proposals = useInfiniteQuery({
    key: ['transactions', 'proposals'],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/repayment-suggestions', {
          params: { query: { cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (last) => last.next_cursor,
  })
  const settings = useInfiniteQuery({
    key: ['transactions', 'repayment-settings'],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/repayment-settings', {
          params: { query: { cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (last) => last.next_cursor,
  })
  return { open, proposals, settings }
}

export function useRepaymentArea() {
  const { t } = useI18n()
  const session = useSessionStore()
  return (space: string) =>
    space === session.me?.personal_space_id
      ? t('accounts.personal')
      : (session.me?.household?.name ?? t('repayment.shared'))
}
