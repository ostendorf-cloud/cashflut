// SPDX-License-Identifier: Elastic-2.0

import { docsLink, type Settings } from '../../shared/settings'

// The settings of the build: shared/settings.ts. They are written into every page. The file server
// writes the real addresses into the page when it starts, so the page a browser or a crawler gets
// is complete and the page the browser renders agrees with it.
export function useSiteSettings(): Settings {
  return useRuntimeConfig().public as unknown as Settings
}

// A link is null when its address is not set.
export function useSiteLinks() {
  const settings = useSiteSettings()
  const { locale } = useI18n()
  return computed(() => {
    const repository = settings.repositoryUrl || null
    return {
      app: settings.appUrl || null,
      docs: docsLink(settings, locale.value),
      start: docsLink(settings, locale.value, '/getting-started/run-cashflut'),
      install: docsLink(settings, locale.value, '/getting-started/install-with-helm'),
      repository,
      license: repository ? `${repository}/blob/main/LICENSE` : null,
      // The legal pages have no default: no address, no link.
      imprint: settings.imprintUrl || null,
      privacy: settings.privacyUrl || null,
    }
  })
}

// A link is rendered from a list with no entry or one, not from an element with v-if: the file
// server removes the element of an empty address, and Vue would expect a comment in its place.
export function oneOrNone(address: string | null): string[] {
  return address ? [address] : []
}
