// SPDX-License-Identifier: Elastic-2.0

import { describe, expect, it } from 'vitest'
import { logoPath } from '../app/utils/logo'

describe('logo of an account', () => {
  it('puts an uploaded picture before the logo of the bank', () => {
    expect(logoPath({ picture_id: 'a', logo_id: 'b' })).toBe('/v1/account-pictures/a/content')
    expect(logoPath({ picture_id: null, logo_id: 'b' })).toBe('/v1/bank-logos/b/content')
  })
  it('has no address without either', () => {
    expect(logoPath({ picture_id: null, logo_id: null })).toBeNull()
    expect(logoPath({})).toBeNull()
  })
})
