// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

const root = new URL('../../../', import.meta.url)

function source(path: string) {
  return readFileSync(new URL(path, root), 'utf8')
}

function captures(text: string, pattern: RegExp) {
  const match = text.match(pattern)
  assert.ok(match, `Missing ${pattern}`)
  return match.slice(1)
}

function bytes(text: string, pattern: RegExp) {
  const [size, shift] = captures(text, pattern).map(Number)
  return size * 2 ** shift
}

// Read the exact version selected by go.mod, including local replacements.
const accounts = execFileSync('go', ['list', '-f', '{{.Dir}}', 'github.com/ostendorf-cloud/accounts-go'], {
  cwd: root,
  encoding: 'utf8',
}).trim()
const profile = readFileSync(join(accounts, 'picture.go'), 'utf8')
const logo = source('internal/logo/picture.go')
const config = source('internal/config/config.go')
const serve = source('internal/config/serve.go')
const smtp = source('internal/config/smtp.go')
const mib = 2 ** 20

for (const directory of ['docs', 'docs/de']) {
  test(`${directory} gives the account and profile picture limits`, () => {
    const manual = source(`${directory}/02.guides/04.keep-a-manual-account.md`)
    const account = source(`${directory}/02.guides/14.manage-your-account.md`)
    const [size, side] = captures(manual, /PNG.*?(\d+) MiB.*?(\d+) [pP]ixel/)
    assert.equal(Number(size) * mib, bytes(logo, /MaxPicture\s*= (\d+) << (\d+)/))
    assert.equal(side, captures(logo, /maxPicturePixels = (\d+)/)[0])

    const [upload, pixels, millions, scans] = captures(
      account,
      /WebP.*?(\d+) MiB.*?(\d+) [pP]ixel.*?(\d+) [mM]illion.*?JPEG.*?(\d+) [sS]cans/,
    )
    assert.equal(Number(upload) * mib, bytes(profile, /maxUpload = (\d+) << (\d+)/))
    const [width, height, area] = captures(profile, /w <= (\d+) && h <= (\d+) && w <= (\d+)\/h/)
    assert.equal(pixels, width)
    assert.equal(pixels, height)
    assert.equal(Number(millions) * 1_000_000, Number(area))
    assert.equal(scans, captures(profile, /maxScans = (\d+)/)[0])
  })

  test(`${directory} matches the duration and SMTP port ranges`, () => {
    const settings = source(`${directory}/04.reference/1.settings.md`)
    function row(name: string) {
      const line = settings.split('\n').find((line) => line.startsWith('| `CASHFLUT_' + name + '` |'))
      assert.ok(line, name)
      return line
    }
    const [minimum, unit] = captures(
      serve,
      /duration\("DB_WAIT", DefaultDBWait, (\d+), time\.(Hour|Minute|Second)\)/,
    )
    assert.match(serve, /d < minimum \|\| d > maximum/)
    assert.deepEqual(captures(row('DB_WAIT'), /`(\d+s)` (?:to|bis) `(\w+)`/), [
      minimum + 's',
      '1' + unit[0].toLowerCase(),
    ])

    const [timeout] = captures(config, /maxShutdownTimeout\s+= (\d+) \* time.Minute/)
    const [delay] = captures(config, /maxDrainDelay\s+= time\.(Hour|Minute|Second)/)
    assert.match(config, /d <= 0 \|\| d > maxShutdownTimeout/)
    assert.match(config, /d < 0 \|\| d > maxDrainDelay/)
    assert.deepEqual(
      captures(
        row('SHUTDOWN_TIMEOUT'),
        /(?:More than|Mehr als) `(\d+s)`,? (?:and at most|höchstens) `(\w+)`/,
      ),
      ['0s', timeout + 'm'],
    )
    assert.deepEqual(captures(row('SHUTDOWN_DRAIN_DELAY'), /(?:From|Von) `(\d+s)` (?:to|bis) `(\w+)`/), [
      '0s',
      '1' + delay[0].toLowerCase(),
    ])

    const [bits, excluded] = captures(smtp, /ParseUint\(c\.Port, 10, (\d+)\).*port == (\d+)/)
    assert.deepEqual(captures(row('SMTP_PORT'), /Port (?:from|von) (\d+) (?:to|bis) (\d+)/).map(Number), [
      Number(excluded) + 1,
      2 ** Number(bits) - 1,
    ])
  })

  test(`${directory} allows the full import body at the Ingress`, () => {
    const server = source('internal/httpserver/server.go')
    assert.match(server, /maxUploadBytes\s+= importer\.MaxBytes \+ maxBodyBytes/)
    const file = bytes(source('internal/importer/importer.go'), /MaxBytes = (\d+) << (\d+)/)
    const fields = bytes(server, /maxBodyBytes = (\d+) << (\d+)/)
    const guide = source(`${directory}/01.getting-started/2.install-with-helm.md`)
    assert.equal(Number(captures(guide, /(\d+) MiB/)[0]), Math.ceil((file + fields) / mib))
  })
}
