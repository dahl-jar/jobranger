import { afterEach, describe, expect, it, vi } from 'vitest'
import worker from './index.ts'
import { BrokenLimiter, FakeLimiter, RELAY, fakeEnv, relayRequest } from './test/fakeEnv.ts'

const ADDRESS = '192.0.2.10'
const FIRST_NEIGHBOUR = '192.0.2.1'
const SECOND_NEIGHBOUR = '192.0.2.2'
const THIRD_NEIGHBOUR = '192.0.2.3'
const OTHER_NETWORK = '198.51.100.10'
const SPOOFED = '203.0.113.66'
const IPV6_ADDRESS = '2001:db8:1:2::5'

type Call = readonly [path: string, address: string, method: string]

interface Scenario {
  when: string
  env: () => ReturnType<typeof fakeEnv>
  calls: Call[]
  statuses: number[]
  originCalls: number
}

function originReturns(response: Response = new Response('origin')) {
  return vi.spyOn(globalThis, 'fetch').mockResolvedValue(response)
}

function forwarded(origin: ReturnType<typeof originReturns>, call = 0): Request {
  const sent = origin.mock.calls[call]?.[0]
  if (!(sent instanceof Request)) {
    throw new TypeError('origin was not called with a Request')
  }
  return sent
}

afterEach(() => {
  vi.restoreAllMocks()
})

describe('edge worker', () => {
  it('should send the verified address to origin as X-Real-IP', async () => {
    const origin = originReturns()
    const verified = relayRequest('/pair/nonce', ADDRESS, {
      method: 'POST',
      body: '{"v":1}',
      headers: { 'X-Real-IP': SPOOFED, 'X-Forwarded-For': SPOOFED },
    })
    const unverified = new Request(`${RELAY}/pair/nonce`, { method: 'POST', headers: { 'X-Real-IP': SPOOFED } })

    await worker.fetch(verified, fakeEnv())
    await worker.fetch(unverified, fakeEnv())

    const sent = forwarded(origin)
    expect({
      realIp: sent.headers.get('X-Real-IP'),
      forwardedFor: sent.headers.get('X-Forwarded-For'),
      method: sent.method,
      body: await sent.text(),
      unverifiedRealIp: forwarded(origin, 1).headers.get('X-Real-IP'),
    }).toEqual({ realIp: ADDRESS, forwardedFor: null, method: 'POST', body: '{"v":1}', unverifiedRealIp: null })
  })

  it.each<Scenario>([
    {
      when: 'the address spends its budget',
      env: () => fakeEnv({ PAIR_CLIENT: new FakeLimiter(1) }),
      calls: [
        ['/pair/nonce', ADDRESS, 'POST'],
        ['/pair/start', ADDRESS, 'POST'],
      ],
      statuses: [200, 429],
      originCalls: 1,
    },
    {
      when: 'the network spends its budget',
      env: () => fakeEnv({ SESSION_NETWORK: new FakeLimiter(0) }),
      calls: [['/session/cli', ADDRESS, 'POST']],
      statuses: [429],
      originCalls: 0,
    },
    {
      when: 'the address limiter fails and the network spends its budget',
      env: () => fakeEnv({ PAIR_CLIENT: new BrokenLimiter(), PAIR_NETWORK: new FakeLimiter(0) }),
      calls: [['/pair/claim', ADDRESS, 'POST']],
      statuses: [429],
      originCalls: 0,
    },
    {
      when: 'addresses of one network share a budget',
      env: () => fakeEnv({ HUB_CLIENT: new FakeLimiter(1), HUB_NETWORK: new FakeLimiter(2) }),
      calls: [
        ['/hub', FIRST_NEIGHBOUR, 'GET'],
        ['/hub', SECOND_NEIGHBOUR, 'GET'],
        ['/hub', THIRD_NEIGHBOUR, 'GET'],
        ['/hub', OTHER_NETWORK, 'GET'],
      ],
      statuses: [200, 200, 429, 200],
      originCalls: 3,
    },
  ])('should refuse with 429 when $when', async ({ env, calls, statuses, originCalls }) => {
    const origin = originReturns()
    vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const limits = env()
    const results: number[] = []

    for (const [path, address, method] of calls) {
      results.push((await worker.fetch(relayRequest(path, address, { method }), limits)).status)
    }

    expect({ statuses: results, originCalls: origin.mock.calls.length }).toEqual({ statuses, originCalls })
  })

  it('should answer 404 for paths outside the relay groups', async () => {
    const origin = originReturns()

    const result = await worker.fetch(relayRequest('/pair/%2e%2e/healthz', ADDRESS), fakeEnv())

    expect({ status: result.status, originCalls: origin.mock.calls.length }).toEqual({ status: 404, originCalls: 0 })
  })

  it('should log one line per failed limiter without address or error text', async () => {
    originReturns()
    const error = vi.spyOn(console, 'error').mockImplementation(() => undefined)
    const env = fakeEnv({ PAIR_CLIENT: new BrokenLimiter(), PAIR_NETWORK: new BrokenLimiter() })

    await worker.fetch(relayRequest('/pair/nonce', ADDRESS, { method: 'POST' }), env)

    const lines = error.mock.calls.map(([line]) => JSON.parse(String(line)))
    const message = 'edge rate limit check failed, request passed'
    expect(lines).toEqual([
      { message, group: 'pair', tier: 'client', reason: 'Error' },
      { message, group: 'pair', tier: 'network', reason: 'Error' },
    ])
  })

  it('should log refusals without the client address', async () => {
    originReturns()
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    const env = fakeEnv({ HUB_CLIENT: new FakeLimiter(0), PAIR_NETWORK: new FakeLimiter(0) })
    await worker.fetch(relayRequest('/hub', IPV6_ADDRESS), env)

    await worker.fetch(relayRequest('/pair/nonce', ADDRESS, { method: 'POST' }), env)

    const lines = warn.mock.calls.map(([line]) => JSON.parse(String(line)))
    const message = 'edge rate limit refused request'
    expect(lines).toEqual([
      { message, group: 'hub', tier: 'client' },
      { message, group: 'pair', tier: 'network' },
    ])
  })
})
