// SPDX-License-Identifier: Elastic-2.0

import { useInfiniteQuery, useQuery } from '@pinia/colada'
import type { Schemas } from '@cashflut/api-client'
import type { MaybeRefOrGetter } from 'vue'
import type { FigureFilter, StatisticsView } from '../utils/statistics'

// Every server read of the app. The first part of each key is a root that the mutations and the
// live events invalidate.

/** The body of a successful answer. The client throws for every failure. */
export function body<T>(result: { data?: T }): T {
  if (result.data === undefined) throw new Error('The API answered without a body')
  return result.data
}

const limit = 200

export function useAccountsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'list'],
    query: ({ signal }) =>
      collectCatalog(async (cursor) =>
        body(
          await $api.GET('/v1/accounts', { params: { query: { reporting: 'EUR', limit, cursor } }, signal }),
        ),
      ),
  })
}

export function useAccountQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/accounts/{id}', {
          params: { query: { reporting: 'EUR' }, path: { id: toValue(id) } },
          signal,
        }),
      ),
  })
}

/** Interest terms, yearly estimate and suggestion for one savings or fixed-term account. */
export function useAccountInterestQuery(id: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'interest', toValue(id)],
    enabled: () => toValue(enabled),
    query: async ({ signal }) =>
      body(await $api.GET('/v1/accounts/{id}/interest', { params: { path: { id: toValue(id) } }, signal })),
  })
}

/** The imports of an account. Only its manager may read them. */
export function useImportsQuery(id: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['imports', toValue(id)],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/accounts/{id}/imports', {
            params: { path: { id: toValue(id) }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** The transactions, newest first, one page at a time. */
export function useTransactionsQuery(filters: MaybeRefOrGetter<TransactionFilters>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['transactions', filterQuery(toValue(filters))],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/transactions', {
          params: {
            query: {
              ...apiFilters(toValue(filters)),
              reporting: 'EUR',
              limit: 50,
              cursor: pageParam || undefined,
            },
          },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

/** The pending transactions, all at once: there are few of them. */
export function usePendingQuery(filters: MaybeRefOrGetter<TransactionFilters>) {
  const { $api } = useNuxtApp()
  // Pending entries have no category, so the list knows no filter by category.
  const query = () => filterQuery({ ...toValue(filters), category_id: '', unsorted: '' })
  return useQuery({
    key: () => ['pending', query()],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/pending-transactions', {
            params: { query: { ...query(), limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** The categories of every space of the person. */
export function useCategoriesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['categories'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/categories', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The budgets of every space of the person with what is spent of them. */
export function useBudgetsQuery(space?: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['budgets', 'own', toValue(space) || 'all'],
    query: async ({ signal }) => {
      let monthly: Schemas['BudgetSummary'][] = []
      let period: Schemas['ReportPeriod'] | undefined
      let excluded_bookings = 0
      const result = await collect(async (cursor) => {
        const page = body(
          await $api.GET('/v1/budgets', {
            params: {
              query: {
                period: 'own',
                reporting: 'EUR',
                space_id: toValue(space) || undefined,
                limit,
                cursor,
              },
            },
            signal,
          }),
        )
        if (!cursor) {
          monthly = page.monthly ?? []
          period = page.period
          excluded_bookings = page.excluded_bookings ?? 0
        }
        return page
      })
      return { ...result, monthly, period, excluded_bookings }
    },
  })
}

/** The savings goals of every space of the person with what is saved of them. */
export function useGoalsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['goals'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/goals', { params: { query: { reporting: 'EUR', limit, cursor } }, signal })),
      ),
  })
}

export function useForecastQuery(view: MaybeRefOrGetter<StatisticsView>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['forecast', toValue(view)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/forecast', {
          params: { query: { view: toValue(view), reporting: 'EUR' } },
          signal,
        }),
      ),
  })
}

/** The rules of every space of the person, in the order they apply. */
export function useRulesQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['rules'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/category-rules', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useHouseholdQuery() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  const id = computed(() => session.household?.id ?? '')
  return useQuery({
    key: () => ['household', id.value],
    enabled: () => id.value !== '',
    query: async ({ signal }) =>
      body(await $api.GET('/v1/households/{id}', { params: { path: { id: id.value } }, signal })),
  })
}

export function useInvitationsQuery() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  const id = computed(() => session.household?.id ?? '')
  return useQuery({
    key: () => ['invitations', id.value],
    enabled: () => id.value !== '',
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/households/{id}/invitations', {
            params: { path: { id: id.value }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

export function useReceivedInvitationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['received'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/invitations', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The bank applications and the redirect address to register for one. */
export function useApplicationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['applications'],
    query: async ({ signal }) => {
      let redirect = ''
      const result = await collectCatalog(async (cursor) => {
        const page = body(
          await $api.GET('/v1/bank-applications', { params: { query: { limit, cursor } }, signal }),
        )
        redirect = page.redirect_url
        return page
      })
      return { ...result, redirect_url: redirect }
    },
  })
}

export function useConnectionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['connections'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/bank-connections', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The Parqet connections and the redirect address to register for one. */
export function useDepotsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['depots'],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/depot-connections', { params: { query: { limit } }, signal })),
  })
}

export function useConnectedAccountsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'connections'],
    query: ({ signal }) =>
      collectCatalog(async (cursor) =>
        body(
          await $api.GET('/v1/accounts', { params: { query: { connections: true, limit, cursor } }, signal }),
        ),
      ),
  })
}

/** The positions of a depot with a value from Parqet. The key starts like that of the account. */
export function usePositionsQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['accounts', 'positions', toValue(id)],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/accounts/{id}/positions', {
            params: { path: { id: toValue(id) }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

export function useBankCountriesQuery(registration: string) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['bank-countries', registration],
    query: ({ signal }) =>
      collectCatalog(async (cursor) =>
        body(
          await $api.GET('/v1/bank-countries', {
            params: { query: { bank_application_id: registration, limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

export function useBanksQuery(registration: string, country: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['banks', registration, toValue(country)],
    enabled: () => !!toValue(country),
    staleTime: 10 * 60_000,
    query: ({ signal }) => {
      const code = toValue(country)
      return collectCatalog(async (cursor) =>
        body(
          await $api.GET('/v1/banks', {
            params: { query: { bank_application_id: registration, country: code, limit, cursor } },
            signal,
          }),
        ),
      )
    },
  })
}

/** The figures of a period of the person, per currency. Without a month it is the running one. */
export function useStatisticsQuery(
  choice: MaybeRefOrGetter<{ view: StatisticsView; month: string }>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['statistics', 'figures', 'own', toValue(choice).view, toValue(choice).month],
    enabled: () => toValue(enabled),
    query: async ({ signal }) => {
      const { view, month } = toValue(choice)
      return body(
        await $api.GET('/v1/statistics', {
          params: { query: { view, month: month || undefined, period: 'own', reporting: 'EUR' } },
          signal,
        }),
      )
    },
  })
}

/**
 * What is owned and owed, per currency. `own` takes the periods of the person. The key starts like those of the statistics: what changes one changes the
 * other.
 */
export function useNetWorthQuery(
  choice: MaybeRefOrGetter<{ view: StatisticsView; month: string }>,
  all: MaybeRefOrGetter<boolean> = false,
  own = false,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => [
      'statistics',
      'net-worth',
      own ? 'own' : 'month',
      toValue(choice).view,
      toValue(choice).month,
      toValue(all),
    ],
    query: async ({ signal }) => {
      const { view, month } = toValue(choice)
      return body(
        await $api.GET('/v1/net-worth', {
          params: {
            query: {
              view,
              month: month || undefined,
              period: own ? 'own' : undefined,
              reporting: 'EUR',
              all: toValue(all) || undefined,
            },
          },
          signal,
        }),
      )
    },
  })
}

/** The transactions behind a figure, newest first, one page at a time. */
export function useStatisticsTransactionsQuery(
  choice: MaybeRefOrGetter<{ view: StatisticsView; currency: string; filter: FigureFilter }>,
) {
  const { $api } = useNuxtApp()
  const query = () => {
    const { view, currency, filter } = toValue(choice)
    return {
      view,
      currency,
      figure: filter.figure,
      reporting: filter.reporting,
      budget_id: filter.budget_id,
      period: filter.period,
      from: filter.from,
      to: filter.to,
      category_id: filter.category_id.length > 0 ? filter.category_id : undefined,
      unsorted: filter.unsorted || undefined,
      counterparty: filter.counterparty || undefined,
      space_id: filter.space_id || undefined,
      account_id: filter.account_id,
    }
  }
  return useInfiniteQuery({
    key: () => ['statistics', 'transactions', JSON.stringify(query())],
    enabled: () => toValue(choice).currency !== '',
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/statistics/transactions', {
          params: { query: { ...query(), limit: 50, cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

// Every read about contracts is under the root `contracts`.

/** The contracts of every space of the person, ended ones included. */
export function useContractsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'list'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contracts', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractSuggestionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'suggestions'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contract-suggestions', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractRejectionsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'rejections'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/contract-rejections', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useContractSummaryQuery(scope: MaybeRefOrGetter<'person' | 'household'>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'summary', toValue(scope)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/contract-summary', {
          params: { query: { reporting: 'EUR', scope: toValue(scope) } },
          signal,
        }),
      ),
  })
}

/** Whether this installation sends notifications: its key, or null. */
export function usePushConfigQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['push', 'config'],
    query: async ({ signal }) => body(await $api.GET('/v1/push/config', { signal })),
  })
}

/** What the person wants to be notified about, on all devices. */
export function usePushSettingsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['push', 'settings'],
    query: async ({ signal }) => body(await $api.GET('/v1/push/settings', { signal })),
  })
}

/** Whether a model suggests categories, for which spaces, and what it used today. */
export function useAiQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['ai'],
    query: async ({ signal }) => body(await $api.GET('/v1/ai', { signal })),
  })
}

/** The conversations of the person, newest first. */
export function useConversationsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['conversations', 'list'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/conversations', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

export function useConversationQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['conversations', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(await $api.GET('/v1/conversations/{id}', { params: { path: { id: toValue(id) } }, signal })),
  })
}

// Every read about projects is under the root `projects`.

/** The projects of every space of the person with what they cost. */
export function useProjectsQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['projects', 'list'],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/projects', { params: { query: { reporting: 'EUR', limit, cursor } }, signal }),
        ),
      ),
  })
}

export function useProjectQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['projects', 'one', toValue(id)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/projects/{id}', {
          params: { query: { reporting: 'EUR' }, path: { id: toValue(id) } },
          signal,
        }),
      ),
  })
}

/** The transactions of a project, newest first, one page at a time. */
export function useProjectTransactionsQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['projects', 'transactions', toValue(id)],
    initialPageParam: '',
    query: async ({ pageParam, signal }) =>
      body(
        await $api.GET('/v1/projects/{id}/transactions', {
          params: {
            path: { id: toValue(id) },
            query: { reporting: 'EUR', limit: 50, cursor: pageParam || undefined },
          },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

// Every read about tax marks is under the root `tax`.

export function useTaxYearsQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'years'],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/tax-years', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** The own marks that count for a year. */
export function useTaxMarksQuery(year: MaybeRefOrGetter<number>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'marks', toValue(year)],
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/tax-marks', {
            params: { query: { reporting: 'EUR', year: toValue(year), limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

export function useTaxMarkQuery(id: MaybeRefOrGetter<string | null>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'mark', toValue(id)],
    enabled: () => toValue(id) !== null,
    // Gone with the dialog: its form fills once, so a kept answer would bring old values back.
    gcTime: 0,
    query: async ({ signal }) =>
      body(await $api.GET('/v1/tax-marks/{id}', { params: { path: { id: toValue(id) ?? '' } }, signal })),
  })
}

export function useTaxKindsQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'kinds'],
    enabled: () => toValue(enabled),
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(await $api.GET('/v1/tax-kinds', { params: { query: { limit, cursor } }, signal })),
      ),
  })
}

/** Whether the installation has a file store for receipts, and whether it answers. */
export function useFileStorageQuery(enabled: MaybeRefOrGetter<boolean> = true) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'storage'],
    enabled: () => toValue(enabled),
    query: async ({ signal }) => body(await $api.GET('/v1/file-storage', { signal })),
  })
}

/** How many marks and receipts go with a deletion. An empty target is the own Cashflut account. */
export function useTaxCountQuery(target: MaybeRefOrGetter<TaxCountTarget | null>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['tax', 'count', toValue(target) ?? 'closed'],
    enabled: () => toValue(target) !== null,
    // The dialog asks once more each time it opens.
    staleTime: 0,
    query: async ({ signal }) =>
      body(await $api.GET('/v1/tax-mark-counts', { params: { query: toValue(target) ?? {} }, signal })),
  })
}

// Every read about contract documents is under the root `documents`.

/** The documents of a contract, oldest first. */
export function useContractDocumentsQuery(id: MaybeRefOrGetter<string | null>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['documents', 'list', toValue(id)],
    enabled: () => toValue(id) !== null,
    query: ({ signal }) =>
      collect(async (cursor) =>
        body(
          await $api.GET('/v1/contracts/{id}/documents', {
            params: { path: { id: toValue(id) ?? '' }, query: { limit, cursor } },
            signal,
          }),
        ),
      ),
  })
}

/** How many contract documents go with a deletion. An empty target is the own Cashflut account. */
export function useDocumentCountQuery(target: MaybeRefOrGetter<DocumentCountTarget | null>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['documents', 'count', toValue(target) ?? 'closed'],
    enabled: () => toValue(target) !== null,
    // The dialog asks once more each time it opens.
    staleTime: 0,
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/contract-document-counts', { params: { query: toValue(target) ?? {} }, signal }),
      ),
  })
}

export function useCategoryReviewQuery() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['category-review'],
    query: async ({ signal }) => body(await $api.GET('/v1/category-review', { signal })),
  })
}

/** What is left of a period of the person. Without a month it is the running one. */
export function useOverviewQuery(
  report: MaybeRefOrGetter<{ month: string; view: StatisticsView; account_id?: string }>,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['overview', 'own', toValue(report)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/overview', {
          params: {
            query: {
              ...toValue(report),
              month: toValue(report).month || undefined,
              period: 'own',
              reporting: 'EUR',
            },
          },
          signal,
        }),
      ),
  })
}

export type RecurringFilter = NonNullable<
  import('@cashflut/api-client').paths['/v1/recurring']['get']['parameters']['query']
>

export function useRecurringQuery(filter: MaybeRefOrGetter<RecurringFilter> = {}) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'recurring', toValue(filter)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/recurring', {
          params: { query: { ...toValue(filter), reporting: 'EUR' } },
          signal,
        }),
      ),
  })
}

export function useRecurringDownload() {
  const { $api } = useNuxtApp()
  const save = useSaveFile()
  return async (query: RecurringFilter) =>
    save(
      body(
        await $api.GET('/v1/exports/recurring', {
          params: { query: { ...query, reporting: 'EUR' } },
          parseAs: 'blob',
        }),
      ),
      'recurring.csv',
    )
}

/** The effective remainder for the current year, including when no settings are stored. */
export function useInterestTaxQuery(id: MaybeRefOrGetter<string>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['interest-tax', toValue(id)],
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/spaces/{id}/interest-tax-settings', {
          params: { path: { id: toValue(id) } },
          signal,
        }),
      ),
  })
}

export type SortingFilter = NonNullable<
  import('@cashflut/api-client').paths['/v1/spaces/{id}/sorting']['get']['parameters']['query']
>

export function useSortingQuery(
  space: MaybeRefOrGetter<string>,
  filter: MaybeRefOrGetter<SortingFilter> = {},
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['sorting', toValue(space), toValue(filter)],
    staleTime: 0,
    enabled: () => !!toValue(space),
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/spaces/{id}/sorting', {
          params: { path: { id: toValue(space) }, query: toValue(filter) },
          signal,
        }),
      ),
  })
}

export function useTransactionDetail(
  id: string,
  pending: boolean,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: [pending ? 'pending' : 'transactions', 'detail', id],
    enabled: () => toValue(enabled),
    query: async ({ signal }) => {
      const options = { params: { path: { id } }, signal }
      if (pending) return body(await $api.GET('/v1/pending-transactions/{id}', options))
      return body(
        await $api.GET('/v1/transactions/{id}', {
          params: { path: { id }, query: { reporting: 'EUR' } },
          signal,
        }),
      )
    },
  })
}

export function usePaymentOptions(id: MaybeRefOrGetter<string>, enabled: MaybeRefOrGetter<boolean>) {
  const { $api } = useNuxtApp()
  return useQuery({
    key: () => ['contracts', 'options', toValue(id)],
    enabled: () => toValue(enabled),
    query: async ({ signal }) =>
      body(
        await $api.GET('/v1/transactions/{id}/recurrence', { params: { path: { id: toValue(id) } }, signal }),
      ),
  })
}

export function usePayments(id: MaybeRefOrGetter<string>, limit = 30) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['contracts', 'history', toValue(id), limit],
    initialPageParam: '',
    query: async ({ signal, pageParam }) =>
      body(
        await $api.GET('/v1/recurring-payments/{id}', {
          params: { path: { id: toValue(id) }, query: { limit, cursor: pageParam || undefined } },
          signal,
        }),
      ),
    getNextPageParam: (lastPage) => lastPage.next_cursor,
  })
}

export function useRecipient(id: MaybeRefOrGetter<string>, filter: MaybeRefOrGetter<RecipientFilter | null>) {
  const { $api } = useNuxtApp()
  return useInfiniteQuery({
    key: () => ['statistics', 'recipient', toValue(id), JSON.stringify(toValue(filter))],
    enabled: () => !!toValue(filter),
    initialPageParam: '',
    query: async ({ signal, pageParam }) =>
      body(
        await $api.GET('/v1/recipients/{id}', {
          params: {
            path: { id: toValue(id) },
            query: { reporting: 'EUR', ...toValue(filter)!, limit: 30, cursor: pageParam || undefined },
          },
          signal,
        }),
      ),
    getNextPageParam: (last) => last.payments.next_cursor,
  })
}

export function useRecipientGroups() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['statistics', 'recipient-groups'],
    query: async ({ signal }) => body(await $api.GET('/v1/recipient-groups', { signal })),
  })
}

export function useAccountArrangementsQuery() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  return useQuery({
    key: () => ['accounts', 'arrangements', session.me?.id ?? ''],
    query: async ({ signal }) => body(await $api.GET('/v1/account-arrangements', { signal })),
  })
}

export function useHouseholdCounting() {
  const { $api } = useNuxtApp()
  const session = useSessionStore()
  return useQuery({
    key: () => ['household', session.household?.id ?? '', 'counting', session.me?.id ?? ''],
    enabled: () => !!session.household,
    query: async ({ signal }) =>
      body(await $api.GET('/v1/household-counting', { params: { query: { reporting: 'EUR' } }, signal })),
  })
}
