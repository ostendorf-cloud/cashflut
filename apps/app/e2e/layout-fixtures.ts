// SPDX-License-Identifier: Elastic-2.0

import type { Page, TestInfo } from '@playwright/test'
import { test as base } from './fixtures'
import { startServers, type Servers } from './servers'

// Each worker has a mock and a server of the build for itself, so a reset never changes the data
// under the case of another worker.
export const test = base.extend<object, { servers: Servers }>({
  servers: [
    // Playwright reads the first parameter as the list of fixtures, so it has to be a pattern.
    // eslint-disable-next-line no-empty-pattern
    async ({}, use) => {
      const servers = await startServers()
      await use(servers)
      await servers.close()
    },
    { scope: 'worker' },
  ],
  baseURL: ({ servers }, use) => use(servers.app),
  mockOrigin: ({ servers }, use) => use(servers.api),
})

/**
 * The page for checkLayout, which measures every width and restores the window before it throws. So
 * this waits for `settled` before each measurement and keeps a picture of the window as it is when
 * one has a finding or a step fails.
 */
export function watched(page: Page, info: TestInfo, settled: () => Promise<void>, fullPage: boolean) {
  // The steps before the first visit run in the theme of the browser.
  let theme: string | null | undefined = 'light'
  let measured = 0
  async function kept<T>(step: () => Promise<T>, failed: (result: T) => boolean = () => false) {
    const capture = async (kind: string) => {
      const name = `${info.title.replaceAll(/\W+/g, '-')}-${page.viewportSize()?.width}-${theme}${kind}.png`
      const path = info.outputPath(name)
      // The finding counts more than its picture. `attach` would store a second copy.
      await page
        .screenshot({ path, fullPage })
        .then(() => info.attachments.push({ name, path, contentType: 'image/png' }))
        .catch((error: Error) => console.error(`No picture ${name}: ${error.message}`))
    }
    let result: T
    try {
      result = await step()
    } catch (error) {
      await capture('-setup')
      throw error
    }
    if (failed(result)) await capture('')
    return result
  }
  const changed: Partial<Page> = {
    emulateMedia: (options) => {
      theme = options?.colorScheme
      return page.emulateMedia(options)
    },
    goto: (url, options) => kept(() => page.goto(url, options)),
    evaluate: ((measure: () => Promise<string[]>) =>
      kept(
        async () => {
          await settled()
          measured++
          return page.evaluate(measure)
        },
        (messages) => messages.length > 0,
      )) as Page['evaluate'],
  }
  const proxy = new Proxy(page, {
    get(target, key) {
      const value: unknown = Reflect.get(key in changed ? changed : target, key)
      return typeof value === 'function' ? value.bind(target) : value
    },
  })
  return { page: proxy, kept, measured: () => measured }
}
