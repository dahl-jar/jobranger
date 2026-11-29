import 'fake-indexeddb/auto'
import { createStore, get } from 'idb-keyval'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fetchHandle, RelayUnreachableError, TicketRejectedError } from '@/services/relayTransport/fetchHandle'
import { clearPairing, loadPairing, savePairing, type StoredPairing } from '@/services/pairingStore/pairingStorage'
import { TEST_CHANNEL } from '@/__tests__/fakeRelay'
import { storedPairing } from '@/__tests__/relayFixtures'

const race = vi.hoisted(() => ({ armed: false }))

vi.mock('idb-keyval', async (importOriginal) => {
  const actual = await importOriginal<typeof import('idb-keyval')>()
  return {
    ...actual,
    get: async (...args: Parameters<typeof actual.get>) => {
      const value = await actual.get(...args)
      if (race.armed) {
        race.armed = false
        await actual.del(args[0], args[1])
      }
      return value
    },
    update: async (...args: Parameters<typeof actual.update>) => {
      if (race.armed) {
        race.armed = false
        await actual.del(args[0], args[2])
      }
      return actual.update(...args)
    },
  }
})

const RELAY = 'https://relay.example.test'
const ISSUED = {
  channel: TEST_CHANNEL,
  handle: 'handle-two',
  handleExpiresAt: '2026-10-13T08:05:00Z',
  ticket: 'ticket-two',
  ticketExpiresAt: '2027-01-11T08:00:00Z',
}

function relayAnswers(status: number, body: unknown = {}, before: () => Promise<void> = async () => undefined) {
  const fetchMock = vi.fn(async () => {
    await before()
    return new Response(typeof body === 'string' ? body : JSON.stringify(body), { status })
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

let stored: StoredPairing

beforeEach(async () => {
  stored = await storedPairing({ ticketExpiresAt: '2027-01-01T00:00:00Z' })
  await savePairing(stored)
})

afterEach(async () => {
  race.armed = false
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  await clearPairing()
})

describe('fetchHandle', () => {
  it('should post the stored ticket to /session/web', async () => {
    const fetchMock = relayAnswers(200, ISSUED)

    await fetchHandle(RELAY)

    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit]
    expect([url, init.method, new Headers(init.headers).get('content-type'), JSON.parse(String(init.body))]).toEqual([
      `${RELAY}/session/web`,
      'POST',
      'application/json',
      { v: 1, ticket: 'ticket-one' },
    ])
  })

  it('should save the new ticket and its expiry', async () => {
    relayAnswers(200, ISSUED)

    await fetchHandle(RELAY)

    const stored = await loadPairing()
    expect([stored?.ticket, stored?.ticketExpiresAt, stored?.cliStaticPublicKey?.length]).toEqual(['ticket-two', '2027-01-11T08:00:00Z', 32])
  })

  it('should not bring back a pairing cleared while the request ran', async () => {
    relayAnswers(200, ISSUED, clearPairing)
    await fetchHandle(RELAY)
    const clearedBeforeSave = await loadPairing()

    await savePairing(stored)
    relayAnswers(200, ISSUED, async () => {
      race.armed = true
    })
    await fetchHandle(RELAY)
    const clearedDuringSave = await get('current', createStore('jobranger', 'pairing'))

    await savePairing(stored)
    relayAnswers(200, ISSUED, () => savePairing({ ...stored, channel: 'channel-two', ticket: 'ticket-three' }))
    await fetchHandle(RELAY)

    expect([clearedBeforeSave, clearedDuringSave, (await loadPairing())?.ticket]).toEqual([undefined, undefined, 'ticket-three'])
  })

  it.each([
    ['410 ticket_expired', 410, { code: 'ticket_expired' }, TicketRejectedError],
    ['400 invalid_ticket', 400, { code: 'invalid_ticket' }, TicketRejectedError],
    ['another 400 code', 400, { code: 'invalid_request' }, RelayUnreachableError],
    ['a server error', 503, {}, RelayUnreachableError],
    ['a 200 without a handle', 200, { ...ISSUED, handle: '' }, RelayUnreachableError],
    ['a 200 with a handle that is not text', 200, { ...ISSUED, handle: 7 }, RelayUnreachableError],
    ['a 200 that is not JSON', 200, 'not json', RelayUnreachableError],
    ['a 400 that is not JSON', 400, 'not json', RelayUnreachableError],
  ])('should report the relay unreachable unless the ticket is rejected, on %s', async (_, status, body, expected) => {
    relayAnswers(status, body)

    await expect(fetchHandle(RELAY)).rejects.toBeInstanceOf(expected)
  })
})
