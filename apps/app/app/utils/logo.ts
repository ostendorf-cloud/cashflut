// SPDX-License-Identifier: Elastic-2.0

/** The most bytes of a picture of an account. The server takes no more: MaxPicture in internal/logo. */
export const maxPictureBytes = 1024 * 1024
export const pictureTypes = '.png,.jpg,.jpeg,image/png,image/jpeg'

/** Where the API serves the logo, or null without one. An uploaded picture goes before the bank. */
export function logoPath(of: { picture_id?: string | null; logo_id?: string | null }): string | null {
  if (of.picture_id) return `/v1/account-pictures/${of.picture_id}/content`
  return of.logo_id ? `/v1/bank-logos/${of.logo_id}/content` : null
}
