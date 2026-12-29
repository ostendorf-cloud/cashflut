// SPDX-License-Identifier: Elastic-2.0

import { defineConfig, devices } from '@playwright/test'

if (!process.env.DOCS_TEST_URL) throw new Error('Run task check:docs-e2e')

export default defineConfig({
  testDir: './e2e',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: process.env.DOCS_TEST_URL + '/',
  },
})
