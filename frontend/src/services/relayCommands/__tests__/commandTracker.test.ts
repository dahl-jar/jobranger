import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { COMMAND_TIMEOUT_MS, type Command, CommandError, CommandTracker } from '@/services/relayCommands/commandTracker'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { AdMark, ErrorMessage, RunStart, Saved } from '@/contract/payload.gen'

function draftOf<Message extends Command>(command: Message): Omit<Message, 'id'> {
  return Object.fromEntries(Object.entries(command).filter(([key]) => key !== 'id')) as Omit<Message, 'id'>
}

const SAVED = payloadFixtures.saved as Saved
const ERROR = payloadFixtures.error as ErrorMessage
const RUN_START = draftOf(payloadFixtures['run.start'] as RunStart)
const AD_MARK = draftOf(payloadFixtures['ad.mark'] as AdMark)
const SLOW_DELIVERY_MS = 20_000
const TIMED_OUT = 'timeout: no answer from your machine.'
const LOST = 'disconnected: connection lost.'

type Outcome = { saved: Saved } | { error: CommandError } | 'pending'

function track(promise: Promise<Saved>): () => Outcome {
  let outcome: Outcome = 'pending'
  promise.then(
    (saved) => {
      outcome = { saved }
    },
    (error: CommandError) => {
      outcome = { error }
    },
  )
  return () => outcome
}

type Progress = (sent: number, count: number) => void

function label(outcome: Outcome): string {
  if (outcome === 'pending') return outcome
  return 'saved' in outcome ? 'saved' : `${outcome.error.code}: ${outcome.error.message}`
}

function setup(deliver: (command: Command, onProgress: Progress) => Promise<void> = async () => undefined) {
  const delivered: Command[] = []
  const tracker = new CommandTracker(async (command, onProgress) => {
    delivered.push(command)
    await deliver(command, onProgress)
  })
  return { tracker, delivered }
}

function idOf(command: Command | undefined): string {
  return command?.id ?? ''
}

beforeEach(() => {
  vi.useFakeTimers()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('CommandTracker', () => {
  it('should resolve only the command whose id matches the saved ref', async () => {
    const { tracker, delivered } = setup()
    const first = track(tracker.send(RUN_START))
    const second = track(tracker.send(AD_MARK))
    await vi.advanceTimersByTimeAsync(0)

    tracker.settle({ ...SAVED, ref: idOf(delivered[1]) })
    await vi.advanceTimersByTimeAsync(0)
    const afterSaved = [first(), second()]
    tracker.settle({ ...ERROR, ref: idOf(delivered[0]) })
    await vi.advanceTimersByTimeAsync(0)

    expect([afterSaved, first(), delivered]).toEqual([
      ['pending', { saved: { ...SAVED, ref: idOf(delivered[1]) } }],
      { error: new CommandError(ERROR.code, ERROR.message, ERROR.field) },
      [
        { ...RUN_START, id: expect.any(String) },
        { ...AD_MARK, id: expect.not.stringMatching(idOf(delivered[0])) },
      ],
    ])
  })

  it.each([
    { when: 'it is sent', waits: [COMMAND_TIMEOUT_MS - 1, 1], outcomes: ['pending', TIMED_OUT] },
    { when: 'its slow delivery ends', deliver: 'slow', waits: [SLOW_DELIVERY_MS + COMMAND_TIMEOUT_MS - 1, 1], outcomes: ['pending', TIMED_OUT] },
    { when: 'its delivery fails', deliver: 'fails', waits: [0], outcomes: [LOST] },
    {
      when: 'its reply comes before its delivery ends',
      deliver: 'gated',
      act: (tracker: CommandTracker, delivered: Command[], finish: () => void) => {
        tracker.settle({ ...SAVED, ref: idOf(delivered[0]) })
        finish()
      },
      waits: [COMMAND_TIMEOUT_MS],
      outcomes: ['saved'],
    },
    {
      when: 'it is held while the session restarts',
      act: (tracker: CommandTracker) => tracker.hold(),
      waits: [COMMAND_TIMEOUT_MS * 2],
      outcomes: ['pending'],
    },
    {
      when: 'it is held while its delivery runs',
      deliver: 'gated',
      act: (tracker: CommandTracker, _: Command[], finish: () => void) => {
        tracker.hold()
        finish()
      },
      waits: [COMMAND_TIMEOUT_MS * 2],
      outcomes: ['pending'],
    },
    {
      when: 'it is sent again',
      act: (tracker: CommandTracker) => {
        tracker.hold()
        tracker.resendHeld()
      },
      waits: [COMMAND_TIMEOUT_MS],
      outcomes: [TIMED_OUT],
    },
  ])('should reject with timeout only after 15 seconds without a reply when $when', async ({ deliver, act, waits, outcomes }) => {
    let finish: () => void = () => undefined
    const deliveries = {
      slow: () => new Promise<void>((resolve) => setTimeout(resolve, SLOW_DELIVERY_MS)),
      fails: async () => Promise.reject(new Error('session is not ready')),
      gated: () => new Promise<void>((resolve) => (finish = resolve)),
    }
    const { tracker, delivered } = setup(deliver ? deliveries[deliver as keyof typeof deliveries] : undefined)
    const outcome = track(tracker.send(RUN_START))
    if (!deliver || deliver === 'slow') await vi.advanceTimersByTimeAsync(0)
    act?.(tracker, delivered, () => finish())

    const seen: string[] = []
    for (const wait of waits) {
      await vi.advanceTimersByTimeAsync(wait)
      seen.push(label(outcome()))
    }

    expect(seen).toEqual(outcomes)
  })
})
