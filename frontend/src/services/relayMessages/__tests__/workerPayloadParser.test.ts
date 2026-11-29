import { describe, expect, it } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { parseRequest, createWorkerParser, type ParseReply, type ParseRequest, type ParserWorker } from '@/services/relayMessages/workerPayloadParser'

const STATUS = payloadFixtures.status
const SAVED = payloadFixtures.saved

class FakeWorker implements ParserWorker {
  readonly requests: ParseRequest[] = []
  terminated = false
  onmessage: ((event: MessageEvent<ParseReply>) => void) | null = null
  onerror: ((event: ErrorEvent) => void) | null = null

  postMessage(request: ParseRequest): void {
    this.requests.push(request)
  }

  terminate(): void {
    this.terminated = true
  }

  reply(index: number): void {
    const request = this.requests[index]
    if (request) this.onmessage?.(new MessageEvent('message', { data: parseRequest(request) }))
  }

  crash(): void {
    this.onerror?.(new Event('error') as ErrorEvent)
  }
}

describe('createWorkerParser', () => {
  it('should match each reply to its own request', async () => {
    const worker = new FakeWorker()
    const parse = createWorkerParser(() => worker)

    const first = parse(JSON.stringify(STATUS))
    const second = parse(JSON.stringify(SAVED))
    worker.reply(1)
    worker.reply(0)

    expect(await Promise.all([first, second])).toEqual([STATUS, SAVED])
  })

  it('should parse in place when the worker fails', async () => {
    const worker = new FakeWorker()
    const parse = createWorkerParser(() => worker)
    let attempts = 0
    const blocked = createWorkerParser(() => {
      attempts += 1
      throw new Error('worker blocked')
    })

    const parsing = parse(JSON.stringify(STATUS))
    worker.crash()
    const blockedParsed = [await blocked(JSON.stringify(STATUS)), await blocked(JSON.stringify(SAVED))]

    expect([await parsing, await parse(JSON.stringify(SAVED)), worker.requests.length, worker.terminated, blockedParsed, attempts]).toEqual([
      STATUS,
      SAVED,
      1,
      true,
      [STATUS, SAVED],
      1,
    ])
  })
})
