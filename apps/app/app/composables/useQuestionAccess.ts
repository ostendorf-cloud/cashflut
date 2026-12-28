// SPDX-License-Identifier: Elastic-2.0

/** Whether the person can ask, and whether the household accounts are left out. */
export function useQuestionAccess() {
  const session = useSessionStore()
  const query = useAiQuery()
  const on = (space: string | undefined) =>
    query.data.value?.spaces.some((item) => item.space_id === space && item.enabled) ?? false

  const spaces = computed(() => query.data.value?.spaces.filter((s) => s.enabled) ?? [])
  const state = computed<'unknown' | 'unconfigured' | 'off' | 'ready'>(() => {
    if (!query.data.value) return 'unknown'
    if (spaces.value.length) return 'ready'
    if (!query.data.value.available && !query.data.value.spaces.some((s) => s.allow_own))
      return 'unconfigured'
    return 'off'
  })
  const householdOff = computed(
    () => state.value === 'ready' && !!session.household && !on(session.household.id),
  )
  // An unknown state does not block: the server refuses with its reason.
  const blocked = computed(() => state.value === 'unconfigured' || state.value === 'off')

  return { state, householdOff, blocked, spaces }
}
