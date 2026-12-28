import { clearPairingOf, loadPairing } from '@/services/pairingStore/pairingStorage'
import type { RelayDeps } from '@/hooks/useRelay'
import { type FakeRelay, LONG_DELAY_MS, TEST_AGENT } from '@/services/relaySession/__tests__/fakeRelay'

export function relayDeps(relay: FakeRelay, overrides: Partial<RelayDeps> = {}): RelayDeps {
  return {
    loadPairing,
    clearPairingOf,
    fetchHandle: async () => 'handle-one',
    connect: relay.connect,
    agent: TEST_AGENT,
    retryDelay: () => LONG_DELAY_MS,
    paceClock: relay.clock,
    ...overrides,
  }
}
