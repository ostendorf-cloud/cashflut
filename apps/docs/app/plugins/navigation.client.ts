// SPDX-License-Identifier: Elastic-2.0

// Duxt 0.29 updates its navigation source in a watchEffect. Nuxt can fetch
// the new locale's tree before that effect runs and keep the previous titles.
export default defineNuxtPlugin((app) => {
  app.hook('i18n:localeSwitched', async () => {
    if (app.isHydrating) return
    await nextTick()
    const keys = Object.keys(app._asyncData).filter((key) => key.startsWith('duxt-navigation-'))
    if (keys.length) await app.runWithContext(() => refreshNuxtData(keys))
  })
})
