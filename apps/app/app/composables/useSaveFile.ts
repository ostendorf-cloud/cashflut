// SPDX-License-Identifier: Elastic-2.0

/** Hands content that the app read to the browser as a download. */
export function useSaveFile() {
  return (content: Blob, name: string) => {
    const address = URL.createObjectURL(content)
    const link = document.createElement('a')
    link.href = address
    link.download = name
    link.click()
    URL.revokeObjectURL(address)
  }
}
