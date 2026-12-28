// SPDX-License-Identifier: Elastic-2.0

// Write push-texts.json, manifest.json and sw.js, or check for stale files with --check.
// The installed app and its worker cannot import the app bundle. Keep the title in the worker
// itself so it is available even when the push texts fail to load.
import { product } from '../shared/product.ts'
import { readdir, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { flatten, type Messages } from './i18n-check-lib.ts'

const root = fileURLToPath(new URL('..', import.meta.url))
const resolveName = (text: string) => text.replaceAll('{product}', product)
const prefix = 'push.message.'

const texts: Record<string, Record<string, string>> = {}
const dir = join(root, 'i18n', 'locales')
for (const file of (await readdir(dir)).filter((name) => name.endsWith('.json')).sort()) {
  const flat = flatten(JSON.parse(await readFile(join(dir, file), 'utf8')) as Messages)
  texts[file.replace(/\.json$/, '')] = Object.fromEntries(
    Object.entries(flat)
      .filter(([key]) => key.startsWith(prefix))
      .map(([key, text]) => [key.slice(prefix.length), resolveName(text)]),
  )
}
const outputs = new Map([['push-texts.json', JSON.stringify(texts, null, 2) + '\n']])
for (const file of ['manifest.json', 'sw.js']) {
  outputs.set(file, resolveName(await readFile(join(root, 'scripts', 'templates', file), 'utf8')))
}

for (const [file, output] of outputs) {
  const target = join(root, 'public', file)
  if (process.argv.includes('--check')) {
    if ((await readFile(target, 'utf8').catch(() => '')) !== output) {
      console.error(`public/${file} is stale. Run \`task generate:web-push\`.`)
      process.exitCode = 1
    }
  } else {
    await writeFile(target, output)
    console.log(`Wrote ${target}`)
  }
}
