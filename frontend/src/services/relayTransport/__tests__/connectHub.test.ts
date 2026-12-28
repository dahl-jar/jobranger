import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { connectHub } from '@/services/relayTransport/connectHub'
import type { RelayEvents, RelayTransport } from '@/services/relayTransport/transportTypes'
import { FakeHub } from '@/services/relayTransport/__tests__/fakeHub'

let hub: FakeHub
let transport: RelayTransport | undefined
let events: { onEnvelope: ReturnType<typeof vi.fn>; onPresence: ReturnType<typeof vi.fn>; onClose: ReturnType<typeof vi.fn> }

async function connect(): Promise<RelayTransport> {
  transport = await connectHub(hub.url)('handle-one', events as unknown as RelayEvents)
  return transport
}

beforeEach(async () => {
  hub = await FakeHub.start()
  events = { onEnvelope: vi.fn(), onPresence: vi.fn(), onClose: vi.fn() }
})

afterEach(async () => {
  await transport?.stop()
  transport = undefined
  await hub.stop()
})

describe('connectHub', () => {
  it('should open /hub with the handle as the access token', async () => {
    await connect()

    expect([hub.requestUrls, hub.tokens]).toEqual([['/hub'], ['handle-one']])
  })

  it('should report a close from the relay', async () => {
    await connect()

    hub.closeClient()

    await vi.waitFor(() => expect(events.onClose).toHaveBeenCalledOnce())
  })
})
