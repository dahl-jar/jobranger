import { generateWebKeys, type StoredPairing } from '@/services/pairingStore/pairingStorage'

export const TEST_CHANNEL = 'QzATLaCZ1ciBwANAgYReA3Np4WJ48r7ZPzlZsVwdxSQ'
const CLI_KEY_BYTES = 32

export async function storedPairing(overrides: Partial<StoredPairing> = {}): Promise<StoredPairing> {
  return {
    channel: TEST_CHANNEL,
    ticket: 'ticket-one',
    ticketExpiresAt: '2027-01-11T08:00:00Z',
    pending: false,
    cliStaticPublicKey: new Uint8Array(CLI_KEY_BYTES),
    webStatic: await generateWebKeys(),
    pairedAt: '2026-10-13T08:00:00Z',
    ...overrides,
  }
}
