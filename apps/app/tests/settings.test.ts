// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { notificationWriter } from '../app/utils/notifications'
import { parseEnteredAmount } from '../app/utils/amount'
import { modelInput } from '../app/utils/model'
import { loadSettings, parseSettings } from '../app/utils/runtime-settings'

describe('parseSettings', () => {
  it('reads the address of the API and drops a trailing slash', () => {
    expect(parseSettings({ api_url: 'https://api.example.com/some/path/' })).toEqual({
      api_url: 'https://api.example.com/some/path',
      imprint_url: null,
      privacy_url: null,
    })
  })

  it('reads the legal addresses and leaves an empty one out', () => {
    const settings = parseSettings({
      api_url: 'https://api.example.com',
      imprint_url: 'https://example.com/imprint',
      privacy_url: '',
    })
    expect(settings.imprint_url).toBe('https://example.com/imprint')
    expect(settings.privacy_url).toBeNull()
  })

  it.each([{}, { api_url: '' }, { api_url: null }])(
    'keeps the API on the origin of the app for %j',
    (value) => {
      expect(parseSettings(value).api_url).toBe('')
    },
  )

  it.each([
    null,
    'text',
    { api_url: ' ' },
    { api_url: 'not a url' },
    { api_url: 'ftp://x.test' },
    { api_url: 'https://api.example.com', imprint_url: 'javascript:alert(1)' },
  ])('refuses %j', (value) => {
    expect(() => parseSettings(value)).toThrow()
  })
})

describe('loadSettings', () => {
  it('reads config.json below the base path without a cache', async () => {
    const calls: [string, RequestInit | undefined][] = []
    const fetchMock = (async (url: string, init?: RequestInit) => {
      calls.push([url, init])
      return Response.json({ api_url: 'https://api.example.com' })
    }) as unknown as typeof fetch
    expect(await loadSettings(fetchMock, '/app/')).toMatchObject({ api_url: 'https://api.example.com' })
    expect(calls).toEqual([['/app/config.json', { cache: 'no-store' }]])
  })

  it('fails when the file is not there', async () => {
    const fetchMock = (async () => new Response('', { status: 404 })) as unknown as typeof fetch
    await expect(loadSettings(fetchMock)).rejects.toThrow('status 404')
  })
})

it('includes a model key only for replacement', () => {
  const draft = { protocol: 'openai' as const, endpoint: 'https://ai.example.com/v1', name: 'small' }
  const retained = modelInput('revision', { ...draft, retain: true })
  expect(retained.action).toBe('keep')
  expect(retained).not.toHaveProperty('key')
  expect(modelInput('revision', { ...draft, retain: false, key: 'example' })).toMatchObject({
    action: 'replace',
    key: 'example',
  })
})

it('keeps an adjacent switch change after a failed amount save and accepts a retry', async () => {
  const calls: unknown[] = []
  const write = notificationWriter(async (change) => {
    calls.push(change)
    if (calls.length === 1) throw new Error('offline')
  })
  const amount = { low_leftover_below: parseEnteredAmount('de-DE', '250,50')! }
  const first = write(amount)
  const next = write({ low_leftover: true })
  await expect(first).rejects.toThrow('offline')
  await next
  await write(amount)
  expect(calls).toEqual([{ low_leftover_below: '250.50' }, { low_leftover: true }, amount])
  expect(parseEnteredAmount('de-DE', '-1')).toBeNull()
})
