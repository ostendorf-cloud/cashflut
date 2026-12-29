// SPDX-License-Identifier: Elastic-2.0

// The page a provider leads back to has no language in its address. This tab remembers the language
// it left with.
const key = 'cashflut-return-locale'

export function keepReturnLocale(code: string): void {
  try {
    sessionStorage.setItem(key, code)
  } catch {
    // The browser blocks the storage. The page takes the language of the browser.
  }
}

/** The kept language when it is one of `codes`. */
export function returnLocale<Code extends string>(codes: readonly Code[]): Code | undefined {
  try {
    return codes.find((code) => code === sessionStorage.getItem(key))
  } catch {
    return undefined
  }
}
