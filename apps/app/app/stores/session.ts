// SPDX-License-Identifier: Elastic-2.0

import { useQueryCache } from '@pinia/colada'
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { ApiError, type Me } from '@cashflut/api-client'
import { accountClient } from '#ui/accounts'

type Account = {
  id: string
  email: string
  displayName?: string
  pictureVersion?: string
  pictureUrl?: string
}

// The session of the person, filled from GET /v1/me.
export const useSessionStore = defineStore('session', () => {
  const returnRow = ref<{ from: string; detail: string; id: string; top: number; pages: number }>()
  const me = ref<Me | null>(null)
  const household = computed(() => me.value?.household ?? null)
  /** The address of the picture of the person, with the person it belongs to. */
  const picture = ref<{ id: string; url?: string } | null>(null)
  const pictureUrl = computed(() => (picture.value?.id === me.value?.id ? picture.value?.url : undefined))
  const loaded = ref(false)
  let pending: Promise<Me | null> | null = null

  let shown = 0

  async function showPicture(id: string, version?: string | null, inline?: string) {
    const turn = ++shown
    const { $accounts } = useNuxtApp()
    if (!version) picture.value = { id }
    else if (!$accounts.fetch)
      picture.value = { id, url: `${$accounts.mount}/v1/accounts/${id}/pictures/${version}` }
    else if (inline) picture.value = { id, url: inline }
    else {
      const { data } = await accountClient($accounts).GET(
        '/v1/accounts/{account_id}/pictures/{picture_version}',
        { params: { path: { account_id: id, picture_version: version } }, parseAs: 'blob' },
      )
      const url = await inlinePicture(data)
      // The person changed the picture or signed out meanwhile.
      if (turn === shown) picture.value = { id, url }
    }
  }

  /** Asks for the picture. Without an answer the app shows the initials. */
  async function readPicture() {
    const nuxtApp = useNuxtApp()
    try {
      const { data } = await accountClient(nuxtApp.$accounts).GET('/v1/accounts/current/profile')
      await nuxtApp.runWithContext(() => showPicture(data!.account_id, data!.picture_version))
    } catch {
      // The picture is an ornament.
    }
  }

  async function read(): Promise<Me | null> {
    const { $api } = useNuxtApp()
    try {
      const { data } = await $api.GET('/v1/me')
      me.value = data ?? null
      if (me.value) void readPicture()
    } catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) throw error
      me.value = null
    }
    loaded.value = true
    return me.value
  }

  /** Returns the person. Asks the API once, then answers from memory. */
  function load(): Promise<Me | null> {
    if (loaded.value) return Promise.resolve(me.value)
    pending ??= read().finally(() => {
      pending = null
    })
    return pending
  }

  /** Asks the API again, after a change of the household. A failed read keeps what is there. */
  async function reload(): Promise<void> {
    const { $api } = useNuxtApp()
    try {
      const { data } = await $api.GET('/v1/me')
      if (data) me.value = data
    } catch {
      // The next read or the next event brings it.
    }
  }

  /** Takes over what the account settings read or changed. */
  function update(account: Account) {
    if (me.value?.id !== account.id) return
    me.value = { ...me.value, email: account.email, name: account.displayName ?? '' }
    showPicture(account.id, account.pictureVersion, account.pictureUrl).catch(() => {})
  }

  /** Forgets the session and the data that was read with it. The next page asks the API again. */
  function clear() {
    returnRow.value = undefined
    me.value = null
    shown++
    picture.value = null
    loaded.value = false
    const cache = useQueryCache()
    for (const entry of cache.getEntries()) cache.remove(entry)
  }

  /** Ends the session on the server, then forgets it. Throws when the server does not answer. */
  async function signOut() {
    const { $api, $accounts } = useNuxtApp()
    // The device stops getting the notifications of this person. A failure does not stop the
    // sign-out.
    await forgetSubscription($api, useRuntimeConfig().app.baseURL).catch(() => {})
    await accountClient($accounts).DELETE('/v1/sessions/current', {
      params: { header: { Origin: location.origin } },
    })
    clear()
  }

  return { me, returnRow, household, pictureUrl, load, reload, update, clear, signOut }
})
