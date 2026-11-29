import { afterEach, describe, expect, it, vi } from 'vitest'
import { claimPairing } from '@/components/PairPage/claimPairing'

const RELAY = 'https://relay.example.test'
const CHANNEL = 'QzATLaCZ1ciBwANAgYReA3Np4WJ48r7ZPzlZsVwdxSQ'
const CLAIMED = {
  channel: CHANNEL,
  handle: 'handle-one',
  handleExpiresAt: '2026-10-13T08:05:00Z',
  ticket: 'ticket-one',
  ticketExpiresAt: '2027-01-11T08:00:00Z',
}

function relayAnswers(status: number, body: unknown = {}) {
  const fetchMock = vi.fn(async () => new Response(JSON.stringify(body), { status }))
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('claimPairing', () => {
  it.each([
    { name: 'a missing ticket', body: { ...CLAIMED, ticket: undefined } },
    { name: 'a missing handle expiry', body: { ...CLAIMED, handleExpiresAt: undefined } },
    { name: 'a channel that is not 32 bytes', body: { ...CLAIMED, channel: 'AAAA' } },
    { name: 'a channel that is not base64url', body: { ...CLAIMED, channel: CHANNEL.replace('Q', '+') } },
    { name: 'an empty handle', body: { ...CLAIMED, handle: '' } },
    { name: 'a null body', body: null },
    { name: 'a string body', body: 'ok' },
  ])('should call a 200 with $name unreachable', async ({ body }) => {
    relayAnswers(200, body)

    expect(await claimPairing('KQFBMXTW', RELAY)).toEqual({ kind: 'unreachable' })
  })
})
