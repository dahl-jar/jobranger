import { describe, expect, it } from 'vitest'
import { readUploadFile } from '@/components/ContextDocuments/readUploadFile'

const LONGER_THAN_ONE_CHUNK = 0x8000 + 3

function decodeBase64(text: string): Uint8Array<ArrayBuffer> {
  return Uint8Array.from(atob(text), (char) => char.charCodeAt(0))
}

describe('readUploadFile', () => {
  it('should read a file longer than one chunk', async () => {
    const bytes = Uint8Array.from({ length: LONGER_THAN_ONE_CHUNK }, (_, index) => index % 256)

    const result = await readUploadFile(new File([bytes], 'cv.pdf'))

    expect(result.kind === 'ok' && { name: result.file.name, sizeBytes: result.file.sizeBytes, bytes: decodeBase64(result.file.contentB64) }).toEqual({
      name: 'cv.pdf',
      sizeBytes: LONGER_THAN_ONE_CHUNK,
      bytes,
    })
  })
})
