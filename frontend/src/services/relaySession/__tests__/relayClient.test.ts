import { afterEach, describe, expect, it } from 'vitest'
import type { Payload } from '@/contract/payload.gen'
import type { ConnectionState } from '@/services/relayConnection/connectionStore'
import { TicketRejectedError } from '@/services/relayTransport/fetchHandle'
import { connectHub } from '@/services/relayTransport/connectHub'
import { RelayClient, type RelayClientDeps } from '@/services/relaySession/relayClient'
import { FakeHub } from '@/services/relayTransport/__tests__/fakeHub'
import { until } from '@/helpers/__tests__/waitForAsyncWork'
import { CliPeer, FakeRelay, LONG_DELAY_MS, TEST_AGENT, type PeerOptions } from '@/services/relaySession/__tests__/fakeRelay'
import { storedPairing } from '@/services/pairingStore/__tests__/storedPairing'
import type { SeenStorage } from '@/services/pairingStore/lastSeenStorage'

function memoryStorage(): SeenStorage {
  const entries: Record<string, string> = {}
  return {
    getItem: (key) => entries[key] ?? null,
    setItem: (key, value) => {
      entries[key] = value
    },
    removeItem: (key) => {
      Reflect.deleteProperty(entries, key)
    },
  }
}

async function answerUnknownDevice(relay: FakeRelay, peer: CliPeer): Promise<void> {
  await until(() => relay.events !== undefined)
  relay.presence(true)
  await until(() => relay.sent.length > 0)
  peer.sendHello({ t: 'unknown_device' }, relay.sent[0]?.sid)
}

interface Options {
  peer?: PeerOptions
  fetchHandle?: () => Promise<string>
  extra?: Partial<RelayClientDeps>
}

let client: RelayClient | undefined

afterEach(async () => {
  await client?.stop()
  client = undefined
})

async function setup(options: Options = {}) {
  const relay = new FakeRelay()
  const peer = await CliPeer.attach(relay, options.peer)
  const states: ConnectionState[] = []
  const counts = { cleared: 0, handles: 0 }
  const pairing = await storedPairing({ cliStaticPublicKey: peer.cli.staticPublic })
  client = new RelayClient({
    loadPairing: async () => pairing,
    clearPairingOf: async () => void (counts.cleared += 1),
    fetchHandle:
      options.fetchHandle ??
      (async () => {
        counts.handles += 1
        return `handle-${counts.handles}`
      }),
    connect: relay.connect,
    agent: TEST_AGENT,
    retryDelay: () => LONG_DELAY_MS,
    seenStorage: memoryStorage(),
    onState: (state) => states.push(state),
    onMessage: () => undefined,
    onDisconnect: () => undefined,
    onSessionReset: () => undefined,
    onReady: () => undefined,
    ...options.extra,
  })
  return { client, relay, peer, states, counts, last: () => states.at(-1) }
}

type Context = Awaited<ReturnType<typeof setup>>

async function ready(options: Options = {}): Promise<Context> {
  const context = await setup(options)
  await context.client.start()
  context.relay.presence(true)
  await until(() => context.last()?.kind === 'ready')
  return context
}

describe('RelayClient', () => {
  it('should authenticate the hub with the handle alone', async () => {
    const hub = await FakeHub.start()
    const context = await setup({ extra: { connect: connectHub(hub.url) } })

    await context.client.start()
    hub.call('Presence', { cli_online: true, browsers: 1 })
    await until(() => hub.invocations.length > 0)

    expect([hub.tokens, hub.invocations.map((invocation) => invocation.target)]).toEqual([['handle-1'], ['Send']])
    await context.client.stop()
    await hub.stop()
  })

  it('should forget the pairing when the ticket is rejected', async () => {
    const context = await setup({ fetchHandle: async () => Promise.reject(new TicketRejectedError()) })

    await context.client.start()

    expect([context.last(), context.counts.cleared]).toEqual([{ kind: 'unpaired', reason: 'ticket' }, 1])
  })

  it('should keep the pairing when the machine does not know this browser', async () => {
    const context = await setup({ peer: { replyToCommit: false } })
    await context.client.start()

    await answerUnknownDevice(context.relay, context.peer)
    await until(() => context.last()?.kind === 'failed')

    expect([context.last(), context.counts.cleared]).toEqual([{ kind: 'failed', reason: 'unknown_device' }, 0])
  })

  it('should unpair on the machine and in the browser', async () => {
    const context = await ready()

    await context.client.unpair()

    expect([context.peer.received.map((text) => (JSON.parse(text) as Payload).type), context.counts.cleared, context.last()]).toEqual([
      ['unpair'],
      1,
      { kind: 'unpaired' },
    ])
  })
})
