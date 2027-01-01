// SPDX-License-Identifier: Elastic-2.0

import type { CategoryRulePreview, Schemas } from '@cashflut/api-client'
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'

type Input = Schemas['CategoryRulePreviewInput']

/** How long an edit may still be followed by the next key. */
const pause = 300
const firstPage = 3
const nextPage = 20

/**
 * What saving a rule does, asked again after every edit. A result only counts for the input it was
 * asked with: an edit drops it at once, and an answer that arrives later is ignored. `input` is
 * undefined while there is nothing to ask, such as an incomplete form or a closed panel.
 */
export function useRulePreview(
  input: () => Input | undefined,
  send: (input: Input) => Promise<CategoryRulePreview>,
) {
  const key = computed(() => {
    const value = input()
    return value ? JSON.stringify(value) : ''
  })
  const preview = shallowRef<CategoryRulePreview | null>(null)
  const failure = shallowRef<unknown>(null)
  const loading = ref(false)
  let run = 0
  let timer: ReturnType<typeof setTimeout> | undefined

  async function request(more: boolean) {
    const value = input()
    const previous = more ? preview.value : null
    if (!value || (more && !previous?.next_cursor)) return
    clearTimeout(timer)
    const current = ++run
    if (!more) preview.value = null
    failure.value = null
    loading.value = true
    try {
      const result = await send(
        previous
          ? { ...value, limit: nextPage, cursor: previous.next_cursor }
          : { ...value, limit: firstPage },
      )
      if (current !== run) return
      // The bookings or rules changed in between, so the pages no longer belong together.
      if (previous && previous.version !== result.version) return void request(false)
      preview.value = previous ? { ...result, items: [...previous.items, ...result.items] } : result
    } catch (error) {
      if (current === run) failure.value = error
    } finally {
      if (current === run) loading.value = false
    }
  }

  function drop() {
    run++
    clearTimeout(timer)
    preview.value = null
    failure.value = null
    loading.value = false
  }

  watch(
    key,
    (value) => {
      drop()
      if (!value) return
      loading.value = true
      timer = setTimeout(() => void request(false), pause)
    },
    { immediate: true, flush: 'sync' },
  )
  onScopeDispose(drop)

  return { preview, failure, loading, more: () => request(true), refresh: () => request(false) }
}
