// SPDX-License-Identifier: Elastic-2.0

import { useMutation, useQueryCache } from '@pinia/colada'
import { ApiError, type CsvMapping, type Language, type Schemas } from '@cashflut/api-client'

/** Every change the app makes. A change refreshes the reads it touches. */
export function useMutations(onSorted?: () => Promise<void>) {
  const { $api } = useNuxtApp()
  const cache = useQueryCache()
  const session = useSessionStore()

  /** Resolves when the reads on the screen are there again. */
  function reread(...roots: string[]) {
    // A budget and a project add up the same transactions as the statistics.
    const all = new Set(roots.includes('statistics') ? [...roots, 'budgets', 'projects'] : roots)
    // Goals count balances, and the forecast balances, transactions and contracts.
    if (['statistics', 'contracts', 'accounts'].some((root) => all.has(root))) {
      all.add('goals')
      all.add('forecast')
    }
    if (['forecast', 'goals', 'connections', 'household', 'transactions'].some((root) => all.has(root)))
      all.add('overview')
    // A contract takes its documents along.
    if (all.has('transactions')) all.add('sorting')
    if (all.has('transactions')) all.add('categories')
    if (all.has('contracts')) {
      all.add('documents')
      all.add('transactions')
    }
    return Promise.all([...all].map((root) => cache.invalidateQueries({ key: [root] })))
  }

  function refresh(...roots: string[]) {
    void reread(...roots)
  }

  /** A change of the household changes who sees which account. */
  async function refreshHousehold() {
    await session.reload()
    refresh(
      'household',
      'invitations',
      'received',
      'accounts',
      'transactions',
      'statistics',
      'pending',
      'categories',
      'category-review',
      'rules',
      'contracts',
      'conversations',
      'ai',
      'tax',
    )
  }

  const createHousehold = useMutation({
    mutation: async (name: string) => body(await $api.POST('/v1/households', { body: { name } })),
    onSettled: refreshHousehold,
  })
  const renameHousehold = useMutation({
    mutation: async (input: { id: string; name: string }) =>
      body(
        await $api.PATCH('/v1/households/{id}', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSettled: refreshHousehold,
  })
  const leaveHousehold = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/households/{id}/leave', { params: { path: { id } } })
    },
    onSettled: refreshHousehold,
  })
  const invite = useMutation({
    mutation: async (input: { id: string; email: string; person_id?: string }) =>
      body(
        await $api.POST('/v1/households/{id}/invitations', {
          params: { path: { id: input.id } },
          body: { email: input.email, person_id: input.person_id },
        }),
      ),
    onSettled: () => refresh('invitations'),
  })
  const withdrawInvitation = useMutation({
    mutation: async (input: { id: string; invitationId: string }) => {
      await $api.DELETE('/v1/households/{id}/invitations/{invitation_id}', {
        params: { path: { id: input.id, invitation_id: input.invitationId } },
      })
    },
    onSettled: () => refresh('invitations'),
  })
  const acceptInvitation = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/invitations/{id}/accept', { params: { path: { id } } })),
    onSettled: refreshHousehold,
  })
  const declineInvitation = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/invitations/{id}/decline', { params: { path: { id } } })
    },
    onSettled: () => refresh('received'),
  })

  const updateAccount = useMutation({
    mutation: async (input: { id: string; changes: Schemas['AccountInput'] }) =>
      body(
        await $api.PATCH('/v1/accounts/{id}', {
          params: { path: { id: input.id } },
          body: input.changes,
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'pending', 'statistics', 'contracts'),
  })
  // The logo stands beside the account only, so no transaction or figure changes.
  const chooseBank = useMutation({
    mutation: async (input: { id: string; institution: Schemas['Institution'] | null }) =>
      body(
        await $api.PATCH('/v1/accounts/{id}', {
          params: { path: { id: input.id } },
          body: input.institution ? { institution: input.institution } : { clear_institution: true },
        }),
      ),
    onSettled: () => refresh('accounts'),
  })
  const uploadPicture = useMutation({
    mutation: async (input: { id: string; file: File }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/picture', {
          params: { path: { id: input.id } },
          body: { file: '' },
          bodySerializer: () => uploadForm(input.file, {}),
        }),
      ),
    onSettled: () => refresh('accounts'),
  })
  const removePicture = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/accounts/{id}/picture', { params: { path: { id } } })
    },
    onSettled: () => refresh('accounts'),
  })
  const deleteAccount = useMutation({
    mutation: async ({ id, documentSet }: { id: string; documentSet?: string }) => {
      await $api.DELETE('/v1/accounts/{id}', {
        params: { path: { id }, header: { 'X-Document-Set': documentSet } },
      })
    },
    // Only the list: the page of the deleted account is still open and would ask for it once more.
    onSuccess: () => {
      void cache.invalidateQueries({ key: ['accounts', 'list'] })
      void cache.invalidateQueries({ key: ['accounts', 'arrangements'] })
      refresh('transactions', 'pending', 'statistics', 'contracts', 'tax')
    },
  })
  const updateShares = useMutation({
    mutation: async ({ id, accounts }: { id: string; accounts: Schemas['AccountSplit'][] }) => {
      await $api.PATCH('/v1/households/{id}/shares', { params: { path: { id } }, body: { accounts } })
    },
    onError: async (error) => {
      if (error instanceof ApiError && error.code === 'shares_changed') await reread('accounts', 'household')
    },
    onSuccess: () =>
      reread('accounts', 'household', 'statistics', 'contracts', 'transactions', 'net-worth', 'overview'),
  })
  const assignAccount = useMutation({
    mutation: async (input: { id: string; assignment: Schemas['AssignmentInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/assignment', {
          params: { path: { id: input.id } },
          body: input.assignment,
        }),
      ),
    // A move can copy categories into the other space.
    onSettled: () =>
      refresh('accounts', 'transactions', 'pending', 'categories', 'rules', 'statistics', 'contracts'),
  })

  const createAccount = useMutation({
    mutation: async (input: Schemas['AccountCreateInput']) =>
      body(await $api.POST('/v1/accounts', { body: input })),
    // An IBAN makes payments to the new account transfers.
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const setBalance = useMutation({
    mutation: async (input: { id: string; balance: Schemas['BalanceInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/balance', {
          params: { path: { id: input.id } },
          body: input.balance,
        }),
      ),
    onSettled: () => refresh('accounts', 'statistics', 'contracts'),
  })
  const saveInterestTax = useMutation({
    mutation: async (input: { id: string; settings: Schemas['InterestTaxSettings'] }) =>
      body(
        await $api.PUT('/v1/spaces/{id}/interest-tax-settings', {
          params: { path: { id: input.id } },
          body: input.settings,
        }),
      ),
    onSuccess: () => reread('interest-tax', 'accounts'),
  })
  const createInterestTerm = useMutation({
    mutation: async (input: { accountId: string; term: Schemas['InterestTermInput'] }) =>
      body(
        await $api.POST('/v1/accounts/{id}/interest-terms', {
          params: { path: { id: input.accountId } },
          body: input.term,
        }),
      ),
    onSettled: () => refresh('accounts'),
  })
  const updateInterestTerm = useMutation({
    mutation: async (input: { accountId: string; termId: string; term: Schemas['InterestTermInput'] }) =>
      body(
        await $api.PUT('/v1/accounts/{id}/interest-terms/{term_id}', {
          params: { path: { id: input.accountId, term_id: input.termId } },
          body: input.term,
        }),
      ),
    onSettled: () => refresh('accounts'),
  })
  const deleteInterestTerm = useMutation({
    mutation: async (input: { accountId: string; termId: string }) => {
      await $api.DELETE('/v1/accounts/{id}/interest-terms/{term_id}', {
        params: { path: { id: input.accountId, term_id: input.termId } },
      })
    },
    onSettled: () => refresh('accounts'),
  })
  const addTransaction = useMutation({
    mutation: async (input: Schemas['TransactionCreateInput']) =>
      body(await $api.POST('/v1/transactions', { body: input })),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const changeTransaction = useMutation({
    mutation: async (input: { id: string; entry: Schemas['TransactionInput'] }) =>
      body(
        await $api.PUT('/v1/transactions/{id}', {
          params: { path: { id: input.id } },
          body: input.entry,
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const removeTransaction = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/transactions/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts', 'tax'),
  })

  // An upload is a multipart body. The client only serializes JSON, so the form is built here.
  const previewImport = useMutation({
    mutation: async (input: { id: string; file: File; mapping?: CsvMapping }) =>
      body(
        await $api.POST('/v1/accounts/{id}/import-preview', {
          params: { path: { id: input.id } },
          body: { file: '' },
          bodySerializer: () => uploadForm(input.file, { mapping: input.mapping }),
        }),
      ),
  })
  const createImport = useMutation({
    mutation: async (input: {
      id: string
      file: File
      mapping?: CsvMapping
      digest: string
      include: number[]
      keepMapping: boolean
    }) =>
      body(
        await $api.POST('/v1/accounts/{id}/imports', {
          params: { path: { id: input.id } },
          body: { file: '', digest: '' },
          bodySerializer: () =>
            uploadForm(input.file, {
              mapping: input.mapping,
              digest: input.digest,
              include: input.include,
              keep_mapping: input.keepMapping,
            }),
        }),
      ),
    onSettled: () => refresh('accounts', 'transactions', 'imports', 'statistics', 'contracts'),
  })
  const undoImport = useMutation({
    mutation: async (input: { id: string; importId: string }) => {
      await $api.DELETE('/v1/accounts/{id}/imports/{import_id}', {
        params: { path: { id: input.id, import_id: input.importId } },
      })
    },
    onSettled: () => refresh('accounts', 'transactions', 'imports', 'statistics', 'contracts', 'tax'),
  })

  const addApplication = useMutation({
    mutation: async (input: Schemas['BankApplicationInput']) =>
      body(await $api.POST('/v1/bank-applications', { body: input })),
    onSettled: () => refresh('applications', 'bank-countries', 'banks'),
  })
  const renameApplication = useMutation({
    mutation: async ({ id, name }: { id: string; name: string }) => {
      await $api.PATCH('/v1/bank-applications/{id}', { params: { path: { id } }, body: { name } })
    },
    onSettled: () => refresh('applications', 'connections'),
  })
  const deleteApplication = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/bank-applications/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('applications', 'bank-countries', 'banks'),
  })
  const addConnection = useMutation({
    mutation: async (input: Schemas['BankConnectionInput']) =>
      body(await $api.POST('/v1/bank-connections', { body: input })),
    onSettled: () => refresh('applications', 'connections'),
  })
  const authorizeConnection = useMutation({
    mutation: async (input: { id: string; locale: Language }) =>
      body(
        await $api.POST('/v1/bank-connections/{id}/authorize', {
          params: { path: { id: input.id } },
          body: { locale: input.locale },
        }),
      ),
  })
  const syncConnection = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/bank-connections/{id}/sync', { params: { path: { id } } })
    },
    onSettled: () => refresh('applications', 'connections'),
  })
  const removeConnection = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/bank-connections/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('applications', 'connections', 'accounts', 'pending', 'statistics', 'contracts'),
  })

  const refreshDepots = () => refresh('depots', 'accounts', 'statistics', 'contracts')
  const addDepot = useMutation({
    mutation: async (clientId: string) =>
      body(await $api.POST('/v1/depot-connections', { body: { client_id: clientId } })),
    onSettled: () => refresh('depots'),
  })
  const authorizeDepot = useMutation({
    mutation: async (input: { id: string; locale: Language }) =>
      body(
        await $api.POST('/v1/depot-connections/{id}/authorize', {
          params: { path: { id: input.id } },
          body: { locale: input.locale },
        }),
      ),
  })
  const syncDepot = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/depot-connections/{id}/sync', { params: { path: { id } } })
    },
    onSettled: () => refresh('depots'),
  })
  const setAccountEnabled = useMutation({
    mutation: async ({ id, parent, enabled }: { id: string; parent?: string; enabled: boolean }) => {
      await $api.PUT('/v1/accounts/{id}/enabled', {
        params: { path: { id } },
        body: { connection_id: parent, enabled },
      })
    },
    onSettled: () =>
      reread(
        'accounts',
        'connections',
        'depots',
        'transactions',
        'pending',
        'statistics',
        'contracts',
        'tax',
        'recipients',
        'interest',
      ),
  })
  const removeDepot = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/depot-connections/{id}', { params: { path: { id } } })
    },
    onSettled: refreshDepots,
  })

  const refreshSorting = () =>
    refresh('accounts', 'categories', 'rules', 'transactions', 'statistics', 'contracts')

  const reviewSorting = useMutation({
    mutation: async (input: { id: string; action: Schemas['SortingAction'] }) => {
      await $api.POST('/v1/spaces/{id}/sorting', { params: { path: { id: input.id } }, body: input.action })
    },
    onSuccess: (_, input) => (input.action.action === 'acknowledge' ? undefined : onSorted?.()),
    onSettled: (_, __, input) =>
      input.action.action === 'acknowledge' ? refresh('sorting') : refreshSorting(),
  })
  const undoSorting = useMutation({
    mutation: async (input: { id: string; run_id: string; transaction_id?: string; version?: string }) => {
      const { id, ...payload } = input
      await $api.POST('/v1/spaces/{id}/sorting/undo', { params: { path: { id } }, body: payload })
    },
    onSuccess: () => onSorted?.(),
    onSettled: refreshSorting,
  })
  const createCategory = useMutation({
    mutation: async (input: Schemas['CategoryInput']) =>
      body(await $api.POST('/v1/categories', { body: input })),
    onSettled: refreshSorting,
  })
  const renameCategory = useMutation({
    mutation: async ({ id, ...input }: { id: string } & Schemas['CategoryUpdate']) =>
      body(
        await $api.PATCH('/v1/categories/{id}', {
          params: { path: { id } },
          body: input,
        }),
      ),
    onSettled: refreshSorting,
  })
  const deleteCategory = useMutation({
    mutation: async (input: { id: string; replacementId?: string }) => {
      await $api.DELETE('/v1/categories/{id}', {
        params: { path: { id: input.id }, query: { replacement_id: input.replacementId } },
      })
    },
    onSettled: refreshSorting,
  })
  const saveRule = useMutation({
    mutation: async (input: { id?: string; rule: Schemas['CategoryRuleInput'] }) =>
      body(
        input.id
          ? await $api.PUT('/v1/category-rules/{id}', {
              params: { path: { id: input.id } },
              body: input.rule,
            })
          : await $api.POST('/v1/category-rules', { body: input.rule }),
      ),
    onSettled: refreshSorting,
  })
  const acknowledgeReview = useMutation({
    mutation: async () => {
      await $api.POST('/v1/category-review/acknowledge')
    },
    onSuccess: () => cache.setQueryData(['category-review'], { category_ids: [] }),
  })
  const deleteRule = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/category-rules/{id}', { params: { path: { id } } })
    },
    onSettled: refreshSorting,
  })
  // A preview stores nothing, so it refreshes nothing.
  const previewRule = useMutation({
    mutation: async (input: Schemas['CategoryRulePreviewInput']) =>
      body(await $api.POST('/v1/category-rules/preview', { body: input })),
  })
  const setCategory = useMutation({
    mutation: async (input: { id: string; categoryId: string | null }) =>
      body(
        await $api.PUT('/v1/transactions/{id}/category', {
          params: { path: { id: input.id } },
          body: { category_id: input.categoryId },
        }),
      ),
    onSuccess: () => onSorted?.(),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })
  const resetCategory = useMutation({
    mutation: async (id: string) =>
      body(await $api.DELETE('/v1/transactions/{id}/category', { params: { path: { id } } })),
    onSuccess: () => onSorted?.(),
    onSettled: () => refresh('accounts', 'transactions', 'statistics', 'contracts'),
  })

  // Accepting and dismissing wait for the list: the focus goes to what is left of it.
  const acceptSuggestion = useMutation({
    mutation: async (input: { id: string; categoryId: string }) =>
      body(
        await $api.PUT('/v1/transactions/{id}/category', {
          params: { path: { id: input.id } },
          body: { category_id: input.categoryId },
        }),
      ),
    onSettled: () => reread('transactions', 'statistics', 'contracts'),
  })
  const dismissSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/transactions/{id}/category-suggestion', { params: { path: { id } } })
    },
    onSettled: () => reread('transactions', 'statistics'),
  })
  // Keep draft keys out of the mutation cache, including on failure.
  async function writeModel(
    id: string,
    revision: string,
    action: 'save' | 'test' | 'enable' | 'remove',
    draft?: Schemas['AiDraft'],
  ) {
    const path = { id }
    try {
      if (action === 'enable')
        return body(
          await $api.PUT('/v1/spaces/{id}/ai/confirmation', {
            params: { path },
            body: { revision, acknowledge_automation: true },
          }),
        )
      if (action === 'remove')
        return body(await $api.DELETE('/v1/spaces/{id}/ai/model', { params: { path, query: { revision } } }))
      if (!draft) throw new Error('Missing model draft')
      if (action === 'test')
        return body(await $api.POST('/v1/spaces/{id}/ai/model/test', { params: { path }, body: draft }))
      return body(await $api.PUT('/v1/spaces/{id}/ai/model', { params: { path }, body: draft }))
    } finally {
      refresh('ai', 'transactions', 'statistics')
    }
  }

  // Switching off removes the suggestions.
  const setAiEnabled = useMutation({
    mutation: async (input: { spaceId: string; enabled: boolean; autoApply?: boolean; threshold?: number }) =>
      body(
        await $api.PUT('/v1/spaces/{id}/ai', {
          params: { path: { id: input.spaceId } },
          body: {
            enabled: input.enabled,
            auto_apply: input.autoApply,
            auto_apply_threshold: input.threshold,
          },
        }),
      ),
    onSettled: () => refresh('ai', 'transactions', 'statistics'),
  })

  const setPushSettings = useMutation({
    mutation: async (input: Schemas['PushSettingsInput']) =>
      body(await $api.PATCH('/v1/push/settings', { body: input })),
    onSettled: () => reread('push'),
  })

  const createContract = useMutation({
    mutation: async (input: Schemas['ContractInput']) =>
      body(await $api.POST('/v1/contracts', { body: input })),
    onSettled: () => refresh('contracts'),
  })
  const updateContract = useMutation({
    mutation: async (input: { id: string; contract: Schemas['ContractInput'] }) =>
      body(
        await $api.PUT('/v1/contracts/{id}', {
          params: { path: { id: input.id } },
          body: input.contract,
        }),
      ),
    onSettled: () => refresh('contracts'),
  })
  const deleteContract = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/contracts/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })
  const rejectSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.POST('/v1/contract-suggestions/{id}/reject', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })
  const restoreSuggestion = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/contract-rejections/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('contracts'),
  })

  const createBudget = useMutation({
    mutation: async (input: Schemas['BudgetInput']) =>
      body(await $api.POST('/v1/budgets', { params: { query: { period: 'own' } }, body: input })),
    onSettled: () => refresh('budgets'),
  })
  const updateBudget = useMutation({
    mutation: async (input: { id: string; budget: Schemas['BudgetUpdate'] }) =>
      body(
        await $api.PUT('/v1/budgets/{id}', {
          params: { path: { id: input.id }, query: { period: 'own' } },
          body: input.budget,
        }),
      ),
    onSettled: () => refresh('budgets'),
  })
  const deleteBudget = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/budgets/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('budgets'),
  })

  const createGoal = useMutation({
    mutation: async (input: Schemas['GoalInput']) => body(await $api.POST('/v1/goals', { body: input })),
    onSettled: () => refresh('goals', 'forecast'),
  })
  const updateGoal = useMutation({
    mutation: async (input: { id: string; goal: Schemas['GoalUpdate'] }) =>
      body(await $api.PUT('/v1/goals/{id}', { params: { path: { id: input.id } }, body: input.goal })),
    onSettled: () => refresh('goals', 'forecast'),
  })
  const deleteGoal = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/goals/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('goals', 'forecast'),
  })

  const createProject = useMutation({
    mutation: async (input: Schemas['ProjectInput']) =>
      body(await $api.POST('/v1/projects', { body: input })),
    onSettled: () => refresh('projects'),
  })
  const updateProject = useMutation({
    mutation: async (input: { id: string; project: Schemas['ProjectUpdate'] }) =>
      body(await $api.PUT('/v1/projects/{id}', { params: { path: { id: input.id } }, body: input.project })),
    onSettled: () => refresh('projects'),
  })
  const closeProject = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/projects/{id}/close', { params: { path: { id } } })),
    onSettled: () => reread('projects'),
  })
  const reopenProject = useMutation({
    mutation: async (id: string) =>
      body(await $api.POST('/v1/projects/{id}/reopen', { params: { path: { id } } })),
    onSettled: () => reread('projects'),
  })
  const deleteProject = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/projects/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted project is still open and would ask for it once more.
    onSuccess: () => {
      void cache.invalidateQueries({ key: ['projects', 'list'] })
      refresh('transactions')
    },
  })
  // What a project holds shows on its page and on the rows of the transactions.
  const refreshLinks = () => refresh('projects', 'transactions')
  const addProjectTransaction = useMutation({
    mutation: async (input: { id: string; transactionId: string }) =>
      body(
        await $api.PUT('/v1/projects/{id}/transactions/{transaction_id}', {
          params: { path: { id: input.id, transaction_id: input.transactionId } },
        }),
      ),
    onSettled: refreshLinks,
  })
  const removeProjectTransaction = useMutation({
    mutation: async (input: { id: string; transactionId: string }) => {
      await $api.DELETE('/v1/projects/{id}/transactions/{transaction_id}', {
        params: { path: { id: input.id, transaction_id: input.transactionId } },
      })
    },
    // Awaited: the page of the project moves the focus once the row is gone.
    onSettled: () => reread('projects', 'transactions'),
  })
  const changeProjectSelection = useMutation({
    mutation: async (input: { id: string; action: 'add' | 'remove'; ids: string[] }) => {
      const request = { params: { path: { id: input.id } }, body: { transaction_ids: input.ids } }
      return body(
        input.action === 'add'
          ? await $api.POST('/v1/projects/{id}/add-transactions', request)
          : await $api.POST('/v1/projects/{id}/remove-transactions', request),
      )
    },
    onSettled: refreshLinks,
  })

  const createConversation = useMutation({
    mutation: async (input: Schemas['QuestionInput']) =>
      body(await $api.POST('/v1/conversations', { params: { query: { reporting: 'EUR' } }, body: input })),
    onSettled: () => refresh('conversations', 'ai'),
  })
  const askQuestion = useMutation({
    mutation: async (input: { id: string; question: string }) =>
      body(
        await $api.POST('/v1/conversations/{id}/questions', {
          params: { query: { reporting: 'EUR' }, path: { id: input.id } },
          body: { question: input.question },
        }),
      ),
    onSettled: () => reread('conversations', 'ai'),
  })
  const deleteConversation = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/conversations/{id}', { params: { path: { id } } })
    },
    // Only the list: the page of the deleted conversation is still open and would ask for it again.
    onSuccess: () => void cache.invalidateQueries({ key: ['conversations', 'list'] }),
  })

  // A mark also shows on the row of its transaction.
  const addTaxMark = useMutation({
    mutation: async (input: Schemas['TaxMarkInput']) =>
      body(await $api.POST('/v1/tax-marks', { body: input })),
    onSettled: () => refresh('tax', 'transactions'),
  })
  const changeTaxMark = useMutation({
    mutation: async (input: { id: string; mark: Schemas['TaxMarkUpdate'] }) =>
      body(await $api.PATCH('/v1/tax-marks/{id}', { params: { path: { id: input.id } }, body: input.mark })),
    onSettled: () => refresh('tax'),
  })
  const removeTaxMark = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/tax-marks/{id}', { params: { path: { id } } })
    },
    // Not the single mark: the dialog that asked for it is still open.
    onSuccess: () => {
      for (const part of ['marks', 'years']) void cache.invalidateQueries({ key: ['tax', part] })
      refresh('transactions')
    },
  })
  const addReceipt = useMutation({
    mutation: async (input: { id: string; file: File }) =>
      body(
        await $api.POST('/v1/tax-marks/{id}/receipts', {
          params: { path: { id: input.id } },
          body: { file: '' },
          bodySerializer: () => uploadForm(input.file, {}),
        }),
      ),
    onSettled: () => refresh('tax'),
  })
  const removeReceipt = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/tax-receipts/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('tax'),
  })
  // Only the documents: a file changes nothing that the contracts compute.
  const addDocument = useMutation({
    mutation: async (input: { id: string; file: File }) =>
      body(
        await $api.POST('/v1/contracts/{id}/documents', {
          params: { path: { id: input.id } },
          body: { file: '' },
          bodySerializer: () => uploadForm(input.file, {}),
        }),
      ),
    onSettled: () => refresh('documents'),
  })
  const removeDocument = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/contract-documents/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('documents'),
  })
  const addTaxKind = useMutation({
    mutation: async (name: string) => body(await $api.POST('/v1/tax-kinds', { body: { name } })),
    onSettled: () => refresh('tax'),
  })
  const renameTaxKind = useMutation({
    mutation: async (input: { id: string; name: string }) =>
      body(
        await $api.PATCH('/v1/tax-kinds/{id}', {
          params: { path: { id: input.id } },
          body: { name: input.name },
        }),
      ),
    onSettled: () => refresh('tax'),
  })
  const removeTaxKind = useMutation({
    mutation: async (id: string) => {
      await $api.DELETE('/v1/tax-kinds/{id}', { params: { path: { id } } })
    },
    onSettled: () => refresh('tax'),
  })

  const saveCounting = useMutation({
    mutation: async (settings: Schemas['HouseholdCounting']) => {
      await $api.PUT('/v1/household-counting', { body: settings })
    },
    onSuccess: () => reread('household', 'statistics', 'contracts', 'accounts'),
  })
  const saveOverview = useMutation({
    mutation: async (settings: Schemas['OverviewSettings']) => {
      await $api.PUT('/v1/overview-settings', { body: settings })
    },
    // The period applies to the statistics and to the budgets too.
    onSuccess: () => reread('overview', 'statistics'),
  })
  const changeRecipient = useMutation({
    mutation: async ({ id, input }: { id?: string; input?: Schemas['RecipientGroupInput'] }) => {
      if (id && input) await $api.PUT('/v1/recipient-groups/{id}', { params: { path: { id } }, body: input })
      else if (id) await $api.DELETE('/v1/recipient-groups/{id}', { params: { path: { id } } })
      else if (input) await $api.POST('/v1/recipient-groups', { body: input })
    },
    onSuccess: () => reread('statistics'),
  })
  const choosePayment = useMutation({
    mutation: async ({ id, choice }: { id: string; choice: Schemas['PaymentChoice'] }) => {
      await $api.PUT('/v1/transactions/{id}/recurrence', { params: { path: { id } }, body: choice })
    },
    onSuccess: () => reread('contracts'),
  })
  const saveIncome = useMutation({
    mutation: async ({ id, input }: { id?: string; input: Schemas['IncomeInput'] }) => {
      if (id) await $api.PUT('/v1/recurring-incomes/{id}', { params: { path: { id } }, body: input })
      else await $api.POST('/v1/recurring-incomes', { body: input })
    },
    onSuccess: () => reread('contracts'),
  })
  const changeIncome = useMutation({
    mutation: async ({ id, action }: { id: string; action: 'delete' | 'dismiss' | 'restore' }) => {
      const params = { path: { id } }
      if (action === 'delete') await $api.DELETE('/v1/recurring-incomes/{id}', { params })
      if (action === 'restore') await $api.DELETE('/v1/income-rejections/{id}', { params })
      if (action === 'dismiss') await $api.POST('/v1/income-suggestions/{id}/dismiss', { params })
    },
    onSuccess: () => reread('contracts'),
  })
  return {
    saveCounting,
    saveOverview,
    changeRecipient,
    choosePayment,
    saveIncome,
    changeIncome,
    createHousehold,
    renameHousehold,
    leaveHousehold,
    invite,
    withdrawInvitation,
    acceptInvitation,
    declineInvitation,
    updateAccount,
    chooseBank,
    uploadPicture,
    removePicture,
    deleteAccount,
    updateShares,
    assignAccount,
    createAccount,
    setBalance,
    saveInterestTax,
    createInterestTerm,
    updateInterestTerm,
    deleteInterestTerm,
    addTransaction,
    changeTransaction,
    removeTransaction,
    previewImport,
    createImport,
    undoImport,
    addApplication,
    renameApplication,
    deleteApplication,
    addConnection,
    authorizeConnection,
    syncConnection,
    removeConnection,
    addDepot,
    authorizeDepot,
    syncDepot,
    setAccountEnabled,
    removeDepot,
    createCategory,
    renameCategory,
    deleteCategory,
    saveRule,
    acknowledgeReview,
    reviewSorting,
    undoSorting,
    deleteRule,
    previewRule,
    setCategory,
    resetCategory,
    acceptSuggestion,
    dismissSuggestion,
    writeModel,
    setAiEnabled,
    setPushSettings,
    createContract,
    updateContract,
    deleteContract,
    rejectSuggestion,
    restoreSuggestion,
    createBudget,
    updateBudget,
    deleteBudget,
    createGoal,
    updateGoal,
    deleteGoal,
    createProject,
    updateProject,
    closeProject,
    reopenProject,
    deleteProject,
    addProjectTransaction,
    removeProjectTransaction,
    changeProjectSelection,
    createConversation,
    askQuestion,
    deleteConversation,
    addTaxMark,
    changeTaxMark,
    removeTaxMark,
    addReceipt,
    removeReceipt,
    addDocument,
    removeDocument,
    addTaxKind,
    renameTaxKind,
    removeTaxKind,
  }
}
