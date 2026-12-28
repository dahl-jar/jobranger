import 'fake-indexeddb/auto'
import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { createQueryClient } from '@/components/App/createQueryClient'
import { PairPage } from '@/components/PairPage/PairPage'
import { PairingDepsContext } from '@/components/PairPage/pairingDepsContext'
import { clearPairing, loadPairing, savePairing } from '@/services/pairingStore/pairingStorage'
import { RelayDepsContext } from '@/hooks/useRelay'
import { flush } from '@/helpers/__tests__/waitForAsyncWork'
import { CliPeer, FakeRelay, TEST_AGENT } from '@/services/relaySession/__tests__/fakeRelay'
import { relayDeps } from '@/components/RelayProvider/__tests__/fakeRelayConnection'
import { storedPairing } from '@/services/pairingStore/__tests__/storedPairing'

const QUICK_MS = 500
const OTHER_CHANNEL = 'b3RoZXItY2hhbm5lbC1vdGhlci1jaGFubmVsLW90aGVy'

async function renderPaired(fetchHandle: () => Promise<string>) {
  const relay = new FakeRelay()
  const peer = await CliPeer.attach(relay)
  await savePairing(await storedPairing({ cliStaticPublicKey: peer.cli.staticPublic }))
  render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={[{ pathname: '/pair', state: null }]}>
        <PairingDepsContext value={{ claim: async () => ({ kind: 'unreachable' }), connect: relay.connect, agent: TEST_AGENT }}>
          <RelayDepsContext value={relayDeps(relay, { fetchHandle })}>
            <PairPage />
          </RelayDepsContext>
        </PairingDepsContext>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return userEvent.setup()
}

afterEach(async () => {
  await clearPairing()
})

describe('PairPage while the relay holds the handle request', () => {
  it('should keep a new pairing saved before the late clear', async () => {
    let release: (handle: string) => void = () => undefined
    const user = await renderPaired(() => new Promise((resolve) => (release = resolve)))
    await screen.findByText('Connecting to your machine...')
    await user.click(screen.getByRole('button', { name: 'Pair a different machine' }))
    await screen.findByLabelText('Enter the code it shows', {}, { timeout: QUICK_MS })
    await savePairing(await storedPairing({ channel: OTHER_CHANNEL }))

    release('handle-late')
    await flush()

    expect((await loadPairing())?.channel).toBe(OTHER_CHANNEL)
  })
})
