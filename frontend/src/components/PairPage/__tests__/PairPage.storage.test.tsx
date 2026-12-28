import 'fake-indexeddb/auto'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { PairPage } from '@/components/PairPage/PairPage'
import { PairingDepsContext } from '@/components/PairPage/pairingDepsContext'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { clearPairing, loadPairing, savePairing, StorageError } from '@/services/pairingStore/pairingStorage'
import { until } from '@/helpers/__tests__/waitForAsyncWork'
import { CliPeer, FakeRelay, TEST_AGENT } from '@/services/relaySession/__tests__/fakeRelay'
import { CLAIM_OK } from '@/components/PairPage/__tests__/successfulClaim'

vi.mock('@/services/pairingStore/pairingStorage', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/services/pairingStore/pairingStorage')>()
  return {
    ...actual,
    loadPairing: vi.fn(actual.loadPairing),
    savePairing: vi.fn(actual.savePairing),
  }
})

const STORAGE_MESSAGE = "This browser can't save the pairing. Allow site data and try again."

async function renderPage() {
  const relay = new FakeRelay()
  const peer = await CliPeer.attach(relay)
  const claim = vi.fn(async () => CLAIM_OK)
  const user = userEvent.setup()
  render(
    <MemoryRouter initialEntries={['/pair']}>
      <PairingDepsContext value={{ claim, connect: relay.connect, agent: TEST_AGENT }}>
        <PairPage />
      </PairingDepsContext>
    </MemoryRouter>,
  )
  await user.type(await screen.findByLabelText('Enter the code it shows'), 'KQFBMXTW')
  return { relay, peer, claim, user }
}

afterEach(async () => {
  await clearPairing()
})

describe('PairPage without storage', () => {
  it('should end the pairing with the storage error when the CLI key cannot be saved', async () => {
    const { relay, peer, user } = await renderPage()
    await user.click(screen.getByRole('button', { name: 'Connect' }))
    await waitFor(() => expect(relay.events).toBeDefined())
    relay.presence(true)
    await user.click(await screen.findByRole('button', { name: 'Yes, they match' }))
    await until(() => peer.browserConfirmed)
    vi.mocked(savePairing).mockRejectedValueOnce(new StorageError('saved pairing did not read back with its keys'))

    await peer.sendData(JSON.stringify(payloadFixtures.status))

    expect(await screen.findByRole('alert')).toHaveTextContent(STORAGE_MESSAGE)
    await waitFor(() => expect(screen.getByLabelText('Enter the code it shows')).toHaveFocus())
    await until(() => relay.stopped)
    expect([await loadPairing(), relay.steps().at(-1)]).toEqual([undefined, 'abort'])
  })
})
