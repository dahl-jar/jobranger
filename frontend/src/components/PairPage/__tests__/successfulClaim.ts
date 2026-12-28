import type { ClaimResult } from '@/components/PairPage/claimPairing'
import { TEST_CHANNEL } from '@/services/pairingStore/__tests__/storedPairing'

export const CLAIM_OK: ClaimResult = {
  kind: 'ok',
  channel: TEST_CHANNEL,
  handle: 'handle-one',
  ticket: 'ticket-one',
  ticketExpiresAt: '2027-01-11T08:00:00Z',
}
