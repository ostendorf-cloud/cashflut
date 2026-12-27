// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { fileSize, fileTypes, maxFileBytes } from '../app/utils/file'

describe('the size of a file', () => {
  it('is never zero', () => {
    expect(fileSize('en-US', 1)).toBe('1 kB')
    expect(fileSize('en-US', 1536 * 1024)).toBe('1.5 MB')
    expect(fileSize('de-DE', 1536 * 1024)).toBe('1,5 MB')
  })

  it('has the limit and the types that the server takes', () => {
    expect(maxFileBytes).toBe(10_485_760)
    expect(fileTypes.split(',')).toContain('application/pdf')
  })
})
