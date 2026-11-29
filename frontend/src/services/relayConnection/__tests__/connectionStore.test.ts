import { describe, expect, it } from 'vitest'
import { connectionReducer, type ConnectionState } from '@/services/relayConnection/connectionStore'

const UNPAIRED: ConnectionState = { kind: 'unpaired', reason: 'ticket' }
const FAILED: ConnectionState = { kind: 'failed', reason: 'cli_key' }
const PAIR_AGAIN: ConnectionState = { kind: 'unpaired', reason: undefined }

describe('connectionReducer', () => {
  it.each<{ note: string; state: ConnectionState; event: ConnectionState; next: ConnectionState }>([
    { note: 'a ready event after unpaired', state: UNPAIRED, event: { kind: 'ready' }, next: UNPAIRED },
    { note: 'a ready event after failed', state: FAILED, event: { kind: 'ready' }, next: FAILED },
    { note: 'a failed browser the user pairs again', state: { kind: 'failed', reason: 'unknown_device' }, event: PAIR_AGAIN, next: PAIR_AGAIN },
  ])('should ignore later events once unpaired or failed, apart from the user pairing again: $note', ({ state, event, next }) => {
    expect(connectionReducer(state, event)).toEqual(next)
  })
})
