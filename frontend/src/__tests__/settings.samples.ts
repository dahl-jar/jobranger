import { payloadFixtures } from '@/contract/fixtures.gen'

export function decodeBase64(text: string): Uint8Array<ArrayBuffer> {
  return Uint8Array.from(atob(text), (char) => char.charCodeAt(0))
}

export const CV_UPLOAD = payloadFixtures['cv.upload']
