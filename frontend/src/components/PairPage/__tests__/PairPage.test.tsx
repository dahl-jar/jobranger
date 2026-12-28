import 'fake-indexeddb/auto'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router'
import { afterEach, describe, expect, it } from 'vitest'
import { PairPage } from '@/components/PairPage/PairPage'
import { PairingDepsContext } from '@/components/PairPage/pairingDepsContext'
import { clearPairing } from '@/services/pairingStore/pairingStorage'
import { createQueryClient } from '@/components/App/createQueryClient'
import { RelayDepsContext } from '@/hooks/useRelay'
import { until } from '@/helpers/__tests__/waitForAsyncWork'
import { CLAIM_OK } from '@/components/PairPage/__tests__/successfulClaim'
import { relayDeps } from '@/components/RelayProvider/__tests__/fakeRelayConnection'
import { CliPeer, FakeRelay, TEST_AGENT } from '@/services/relaySession/__tests__/fakeRelay'

async function renderPair() {
  const relay = new FakeRelay()
  await CliPeer.attach(relay)
  const user = userEvent.setup()
  render(
    <QueryClientProvider client={createQueryClient()}>
      <MemoryRouter initialEntries={['/pair']}>
        <PairingDepsContext value={{ claim: async () => CLAIM_OK, connect: relay.connect, agent: TEST_AGENT }}>
          <RelayDepsContext value={relayDeps(relay)}>
            <PairPage />
          </RelayDepsContext>
        </PairingDepsContext>
      </MemoryRouter>
    </QueryClientProvider>,
  )
  return { relay, user }
}

async function submitCode(user: ReturnType<typeof userEvent.setup>, code = 'kqfb-mxtw') {
  await user.type(await screen.findByLabelText('Enter the code it shows'), code)
  await user.click(screen.getByRole('button', { name: 'Connect' }))
}

async function showWords() {
  const context = await renderPair()
  await submitCode(context.user)
  await waitFor(() => expect(context.relay.events).toBeDefined())
  context.relay.presence(true)
  await screen.findByRole('heading', { name: 'Do these words match your terminal?' })
  return context
}

afterEach(async () => {
  await clearPairing()
})

describe('PairPage', () => {
  it('should use a new web key for every pairing', async () => {
    const { relay, user } = await showWords()
    await user.click(screen.getByRole('button', { name: 'No' }))
    await screen.findByText('Pairing cancelled. Run jobranger pair again.')

    await submitCode(user)
    await waitFor(() => expect(relay.handles).toHaveLength(2))
    relay.presence(true)
    await until(() => relay.steps().filter((step) => step === 'commit').length === 2)

    const keys = relay.peer?.commits.map((step) => step.browser_static)
    expect(new Set(keys).size).toBe(2)
  })
})
