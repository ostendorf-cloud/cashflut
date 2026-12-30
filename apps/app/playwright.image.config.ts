// SPDX-License-Identifier: Elastic-2.0

import { defineConfig } from '@playwright/test'

export default defineConfig({
  testDir: 'image',
  use: { baseURL: 'http://localhost:3000', locale: 'en-US', trace: 'off' },
  reporter: 'list',
})
