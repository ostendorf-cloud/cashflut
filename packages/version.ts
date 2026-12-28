// SPDX-License-Identifier: Elastic-2.0

// The image receives the tag without its leading v (scripts/release.py).
export function buildVersion(input: string | undefined) {
  const value = input?.trim() || 'dev'
  const release = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)
  return {
    value,
    releaseNotesUrl: release ? `https://github.com/ostendorf-cloud/cashflut/releases/tag/v${value}` : '',
  }
}
