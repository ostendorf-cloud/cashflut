// SPDX-License-Identifier: Elastic-2.0

import { browserColor } from '@cashflut/theme/browser'

export default defineNuxtPlugin(() => {
  const mode = useColorMode()
  useHead({
    meta: [{ name: 'theme-color', content: () => browserColor(mode.value) }],
  })
})
