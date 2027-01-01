// SPDX-License-Identifier: Elastic-2.0

// Starts a mock API and a server of the static build on free ports of their own, so that several
// workers can change the mock at the same time.
import { spawn, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { createServer, type AddressInfo } from 'node:net'
import { fileURLToPath } from 'node:url'

export interface Servers {
  app: string
  api: string
  close: () => Promise<void>
}

export function freePort(): Promise<string> {
  return new Promise((resolve, reject) => {
    const server = createServer()
    server.on('error', reject)
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address() as AddressInfo
      server.close(() => resolve(String(port)))
    })
  })
}

async function answers(url: string, child: ChildProcess) {
  for (let attempt = 0; attempt < 200; attempt++) {
    if (child.exitCode !== null) throw new Error(`The server of ${url} ended with ${child.exitCode}`)
    try {
      if ((await fetch(url)).ok) return
    } catch {
      // It does not listen yet.
    }
    await new Promise((resolve) => setTimeout(resolve, 100))
  }
  throw new Error(`${url} does not answer`)
}

async function stop(child: ChildProcess) {
  if (child.exitCode !== null || child.signalCode !== null) return
  const ended = once(child, 'exit')
  child.kill()
  await ended
}

export async function startServers(ports: { app?: string; api?: string } = {}): Promise<Servers> {
  const appPort = ports.app ?? (await freePort())
  const apiPort = ports.api ?? (await freePort())
  const app = `http://127.0.0.1:${appPort}`
  const api = `http://127.0.0.1:${apiPort}`
  const env = {
    ...process.env,
    E2E_APP_PORT: appPort,
    E2E_API_PORT: apiPort,
    E2E_APP_ORIGIN: app,
    E2E_API_URL: api,
  }
  const children = ['mock-api.ts', 'static-server.ts'].map((file) =>
    spawn(process.execPath, [fileURLToPath(new URL(file, import.meta.url))], {
      env,
      stdio: ['ignore', 'ignore', 'inherit'],
    }),
  )
  const close = async () => void (await Promise.all(children.map(stop)))
  try {
    await Promise.all([answers(`${api}/health`, children[0]!), answers(`${app}/config.json`, children[1]!)])
  } catch (error) {
    await close()
    throw error
  }
  return { app, api, close }
}
