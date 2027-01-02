// SPDX-License-Identifier: Elastic-2.0

const maxPictureBytes = 256 * 1024

/**
 * The picture as a data address. The avatar of the UI library shows a picture of the own origin or an
 * inline JPEG, and an API on another host is no own origin.
 */
export async function inlinePicture(picture?: Blob): Promise<string | undefined> {
  if (picture?.type !== 'image/jpeg' || picture.size > maxPictureBytes) return undefined
  const bytes = new Uint8Array(await picture.arrayBuffer())
  let text = ''
  for (const byte of bytes) text += String.fromCharCode(byte)
  return 'data:image/jpeg;base64,' + btoa(text)
}
