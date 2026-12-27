// SPDX-License-Identifier: Elastic-2.0

// What the app knows about the files it keeps: the receipts and the documents of the contracts.

export const maxFileBytes = 10 * 1024 * 1024
export const fileTypes = '.pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png'

/** The size of a file in KB or MB, rounded up so that no file has the size zero. */
export function fileSize(locale: string, bytes: number): string {
  const megabytes = bytes >= 1024 * 1024
  return new Intl.NumberFormat(locale, {
    style: 'unit',
    unit: megabytes ? 'megabyte' : 'kilobyte',
    maximumFractionDigits: megabytes ? 1 : 0,
  }).format(megabytes ? bytes / (1024 * 1024) : Math.max(1, Math.ceil(bytes / 1024)))
}
