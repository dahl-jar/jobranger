import { describe, expect, it } from 'vitest'
import { ChunkAssembler, parseAssembled, splitMessage } from '@/services/relayMessages/splitMessage'
import { CHUNK_THRESHOLD_BYTES, REASSEMBLY_TIMEOUT_SECONDS } from '@/contract/messageLimits'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { Chunk, CvUpload, Payload } from '@/contract/payload.gen'

const CV_UPLOAD = payloadFixtures['cv.upload'] as CvUpload
const BASE_BYTES = JSON.stringify({ ...CV_UPLOAD, content_b64: '' }).length
const HUNDRED_KB = 100 * 1024
const TIMEOUT_MS = REASSEMBLY_TIMEOUT_SECONDS * 1000

function cvOfBytes(totalBytes: number): CvUpload {
  return { ...CV_UPLOAD, content_b64: 'A'.repeat(totalBytes - BASE_BYTES) }
}

function chunksOf(message: Payload): Chunk[] {
  return splitMessage(message).filter((part): part is Chunk => part.type === 'chunk')
}

function feed(assembler: ChunkAssembler, chunks: Chunk[], nowMs = 0): Payload | undefined {
  let text: string | undefined
  for (const chunk of chunks) text = assembler.acceptText(chunk, nowMs)
  return text === undefined ? undefined : parseAssembled(text)
}

describe('splitMessage', () => {
  it('should count UTF-8 bytes when deciding to chunk', () => {
    const whole = cvOfBytes(CHUNK_THRESHOLD_BYTES)
    const multibyte = { ...cvOfBytes(CHUNK_THRESHOLD_BYTES - 40), name: `${'é'.repeat(56)}.pdf` }

    expect([splitMessage(whole), chunksOf(cvOfBytes(CHUNK_THRESHOLD_BYTES + 1)).length, chunksOf(multibyte).length]).toEqual([[whole], 2, 2])
  })
})

describe('ChunkAssembler', () => {
  it('should open a new set once an earlier one completes', () => {
    const assembler = new ChunkAssembler()
    const message = cvOfBytes(HUNDRED_KB)
    const [open, done, later] = [chunksOf(message), chunksOf(message), chunksOf(message)]
    feed(assembler, open.slice(0, 1))
    feed(assembler, done)

    expect(feed(assembler, later)).toEqual(message)
  })

  it('should time a set from its last chunk', () => {
    const message = cvOfBytes(HUNDRED_KB)
    const chunks = chunksOf(message)
    const assembler = new ChunkAssembler()
    feed(assembler, chunks.slice(0, 1), 0)
    feed(assembler, chunks.slice(1, -1), TIMEOUT_MS)
    const lateAssembler = new ChunkAssembler()
    feed(lateAssembler, chunks.slice(0, -1), 0)

    expect([feed(assembler, chunks.slice(-1), 2 * TIMEOUT_MS), feed(lateAssembler, chunks.slice(-1), TIMEOUT_MS + 1)]).toEqual([message, undefined])
  })
})
