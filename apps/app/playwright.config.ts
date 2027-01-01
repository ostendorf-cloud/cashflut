// SPDX-License-Identifier: Elastic-2.0

import { availableParallelism } from 'node:os'
import { defineConfig, devices } from '@playwright/test'
import { freePort } from './e2e/servers'

// A free port per test server, picked once per run. The workers read it from the environment.
process.env.E2E_APP_PORT ??= await freePort()
process.env.E2E_API_PORT ??= await freePort()
const app = `http://127.0.0.1:${process.env.E2E_APP_PORT}`
const api = `http://127.0.0.1:${process.env.E2E_API_PORT}`
process.env.E2E_APP_ORIGIN = app
process.env.E2E_API_URL = api

// The suite runs the static build against a small mock API. `task check:web-e2e` builds first.
export default defineConfig({
  testDir: 'e2e',
  testMatch: '**/*.spec.ts',
  // The functional tests share one mock and stay on one worker. Each worker for the layout has
  // servers of its own, so the cases fill the other processors.
  workers: Math.min(Math.max(availableParallelism(), 2), 4),
  retries: 0,
  reporter: [['list']],
  use: { baseURL: app, locale: 'en-US', trace: 'off' },
  projects: [
    {
      name: 'chromium',
      testIgnore: 'layout.spec.ts',
      fullyParallel: false,
      workers: 1,
      use: { ...devices['Desktop Chrome'] },
    },
    {
      name: 'layout',
      testMatch: 'layout.spec.ts',
      fullyParallel: true,
      timeout: 60_000,
      // A step that finds nothing ends before its test, so there is still a page to take a picture of.
      use: { ...devices['Desktop Chrome'], actionTimeout: 10_000 },
    },
  ],
  webServer: [
    { command: 'node e2e/mock-api.ts', url: `${api}/health`, reuseExistingServer: false },
    { command: 'node e2e/static-server.ts', url: `${app}/config.json`, reuseExistingServer: false },
  ],
})
