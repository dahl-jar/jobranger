import { afterEach, describe, expect, it, vi } from 'vitest'
import { encodeBase64Url } from '@/helpers/base64url'
import { STEP_TIMEOUT_SECONDS } from '@/contract/messageLimits'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { CvUpload } from '@/contract/payload.gen'
import { splitMessage } from '@/services/relayMessages/splitMessage'
import { generateWebKeys } from '@/services/pairingStore/pairingStorage'
import type { PaceClock } from '@/services/relayTransport/sendPacer'
import { RESTART_BACKOFF_MS, SessionRunner, type SessionEvent } from '@/services/relaySession/sessionRunner'
import { flush, until } from '@/helpers/__tests__/waitForAsyncWork'
import { CliPeer, FakeRelay, type PeerOptions } from '@/services/relaySession/__tests__/fakeRelay'
import { TEST_CHANNEL } from '@/services/pairingStore/__tests__/storedPairing'

const STATUS = JSON.stringify(payloadFixtures.status)
const MS = 1000
const MEGABYTE = 1024 * 1024
const LARGE_UPLOAD_BYTES = 100 * 1024

interface Options {
  paired?: boolean
  limitRate?: boolean
  peer?: PeerOptions
  paceClock?: PaceClock
}

const PAIR_CODE = 'KQFB-MXTW'

type Context = Awaited<ReturnType<typeof setup>>

async function setup({ paired = false, limitRate = false, peer: peerOptions = {}, paceClock }: Options = {}) {
  const relay = new FakeRelay()
  relay.limitRate = limitRate
  const peer = await CliPeer.attach(relay, peerOptions)
  const events: SessionEvent[] = []
  const runner = new SessionRunner({
    channel: TEST_CHANNEL,
    webStatic: await generateWebKeys(),
    agent: 'Firefox on macOS',
    cliStatic: paired ? peer.cli.staticPublic : undefined,
    pairCode: paired ? undefined : PAIR_CODE,
    onEvent: (event) => events.push(event),
    paceClock: paceClock ?? relay.clock,
  })
  await runner.start(relay.connect, 'handle-one')
  return { relay, peer, runner, events, kinds: () => events.map((event) => event.kind) }
}

function largeUpload(bytes = LARGE_UPLOAD_BYTES): CvUpload {
  return { ...(payloadFixtures['cv.upload'] as CvUpload), content_b64: 'A'.repeat(bytes) }
}

async function nextEvent(context: Context, act: () => unknown): Promise<void> {
  const before = context.events.length
  await act()
  await until(() => context.events.length > before)
}

async function online(context: Context): Promise<void> {
  context.relay.presence(true)
  await until(() => context.events.some((event) => event.kind !== 'handshaking'))
}

async function pairedReady() {
  const context = await setup({ paired: true })
  await online(context)
  return context
}

function expectBrokenAbort(context: Context): void {
  expect([context.relay.steps().at(-1), context.events.at(-1)]).toEqual(['abort', { kind: 'closed', reason: 'broken' }])
}

async function wordsShown(options: Options = {}) {
  const context = await setup(options)
  await online(context)
  return context
}

async function answeredYes() {
  const context = await wordsShown()
  context.runner.answerWords(true)
  await until(() => context.peer.browserConfirmed)
  return context
}

async function pairingVerified() {
  const context = await answeredYes()
  await nextEvent(context, () => context.peer.sendData(STATUS))
  await until(() => context.events.at(-1)?.kind === 'message')
  return context
}

afterEach(() => {
  vi.useRealTimers()
})

describe('SessionRunner', () => {
  it('should hold the browser confirm until the website Yes', async () => {
    const { relay, peer, events, kinds, runner } = await wordsShown()

    await flush()
    const held = [relay.steps(), kinds().includes('ready'), events.at(-1)]
    await nextEvent({ relay, peer, events, kinds, runner }, () => runner.answerWords(false))

    expect([held, [relay.steps().at(-1), events.at(-1)]]).toEqual([
      [['commit', 'reveal'], false, { kind: 'confirming', words: peer.cli.words }],
      ['abort', { kind: 'closed', reason: 'rejected' }],
    ])
  })

  it('should close as refused without a CLI key when the terminal aborts after Yes', async () => {
    const verified = await answeredYes()
    const beforeFrame = verified.events.some((event) => event.kind === 'ready')
    await nextEvent(verified, () => verified.peer.sendData(STATUS))
    await until(() => verified.events.at(-1)?.kind === 'message')
    const context = await answeredYes()

    await nextEvent(context, () => context.peer.sendHello({ t: 'abort' }))

    expect([
      beforeFrame,
      verified.peer.browserConfirmed,
      verified.events.at(-2),
      context.events.some((event) => event.kind === 'ready'),
      context.events.at(-1),
    ]).toEqual([false, true, { kind: 'ready', cliStatic: verified.peer.cli.staticPublic }, false, { kind: 'closed', reason: 'abort' }])
  })

  it('should fail the handshake when the CLI MAC is tampered', async () => {
    const { events, relay } = await wordsShown({ peer: { confirmMac: (mac) => mac.map((byte) => byte ^ 1) } })

    expect([relay.steps().at(-1), events.at(-1)]).toEqual(['abort', { kind: 'failed', reason: 'handshake' }])
  })

  it.each([
    { name: 'another key', stored: () => new Uint8Array(32).fill(5) },
    { name: 'one byte off', stored: (key: Uint8Array) => key.map((byte, index) => (index === key.length - 1 ? byte ^ 1 : byte)) },
  ])('should fail with cli_key when the offer CLI key differs from the stored one: $name', async ({ stored }) => {
    const relay = new FakeRelay()
    const peer = await CliPeer.attach(relay)
    const events: SessionEvent[] = []
    const runner = new SessionRunner({
      channel: TEST_CHANNEL,
      webStatic: await generateWebKeys(),
      agent: 'Firefox on macOS',
      cliStatic: stored(peer.cli.staticPublic),
      onEvent: (event) => events.push(event),
    })
    await runner.start(relay.connect, 'handle-one')

    relay.presence(true)
    await until(() => events.at(-1)?.kind === 'failed')

    expect([relay.steps(), events.at(-1)]).toEqual([['commit', 'abort'], { kind: 'failed', reason: 'cli_key' }])
  })

  it('should close as broken when an offer key gives an all-zero secret', async () => {
    const context = await setup({ peer: { replyToCommit: false } })
    context.relay.presence(true)
    await until(() => context.relay.steps().length === 1)
    const zero = encodeBase64Url(new Uint8Array(32))

    await nextEvent(context, () => context.peer.sendHello({ t: 'offer', cli_static: zero, cli_eph: zero }, context.relay.sids()[0]))

    expectBrokenAbort(context)
  })

  it('should keep restarting when every handshake reaches ready', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const context = await pairedReady()

    for (let round = 0; round <= RESTART_BACKOFF_MS.length; round += 1) {
      const sids = context.relay.sids().length
      context.peer.sendHello({ t: 'abort' })
      await until(() => context.events.at(-1)?.kind === 'closed')
      vi.advanceTimersByTime(RESTART_BACKOFF_MS[0] ?? 0)
      await until(() => context.relay.sids().length > sids && context.events.at(-1)?.kind === 'ready')
    }
    const budget = await setup({ paired: true, peer: { replyToCommit: false } })
    const failHandshake = async (): Promise<void> => {
      const sids = budget.relay.sids().length
      await nextEvent(budget, () => vi.advanceTimersByTime(STEP_TIMEOUT_SECONDS * MS))
      vi.advanceTimersByTime(RESTART_BACKOFF_MS.at(-1) ?? 0)
      await until(() => budget.relay.sids().length > sids || budget.events.at(-1)?.kind === 'failed')
    }
    budget.relay.presence(true)
    await until(() => budget.relay.steps().length === 1)
    for (let round = 1; round < RESTART_BACKOFF_MS.length; round += 1) await failHandshake()
    await nextEvent(budget, () => budget.relay.presence(false))
    const sidsOffline = budget.relay.sids().length
    budget.relay.presence(true)
    await until(() => budget.relay.sids().length > sidsOffline)
    await failHandshake()
    await failHandshake()

    expect([context.relay.sids().length, context.kinds().includes('failed'), budget.kinds().includes('failed')]).toEqual([RESTART_BACKOFF_MS.length + 2, false, false])
  })

  it('should start a new handshake when the CLI comes back online', async () => {
    const context = await pairedReady()
    await nextEvent(context, () => context.relay.presence(false))

    context.relay.presence(true)
    await until(() => context.events.at(-1)?.kind === 'ready')

    expect([context.relay.sids().length, context.kinds().slice(-3)]).toEqual([2, ['offline', 'handshaking', 'ready']])
  })

  it('should send a 1 MB upload to the end under the relay rate limits', async () => {
    let isWaiting = false
    const heldClock: PaceClock = {
      now: () => 0,
      wait: () => {
        isWaiting = true
        return new Promise(() => undefined)
      },
    }
    const held = await setup({ paired: true, paceClock: heldClock })
    await online(held)
    void held.runner.send(largeUpload(MEGABYTE)).catch(() => undefined)
    await until(() => isWaiting)
    const sentAtWait = held.relay.sendCalls
    await flush()
    const context = await setup({ paired: true, limitRate: true })
    await online(context)
    const upload = largeUpload(MEGABYTE)
    const count = splitMessage(upload).length
    const progress: number[][] = []

    await context.runner.send(upload, (sent, total) => progress.push([sent, total]))

    expect([held.relay.sendCalls - sentAtWait, progress.at(-1)]).toEqual([0, [count, count]])
  })

  it('should pass on a chunked CLI message once whole', async () => {
    const context = await pairingVerified()
    const upload = largeUpload()
    const parts = splitMessage(upload)
    const count = context.events.length

    for (const part of parts) await context.peer.sendData(JSON.stringify(part))
    await until(() => context.events.length > count)
    await flush()

    expect(context.events.slice(count)).toEqual([{ kind: 'message', payload: upload }])
  })
})
