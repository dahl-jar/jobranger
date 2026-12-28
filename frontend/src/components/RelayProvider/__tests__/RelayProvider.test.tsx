import { QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'
import { createQueryClient } from '@/components/App/createQueryClient'
import { QUERY_KEYS } from '@/constants/queryKeys'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { Payload } from '@/contract/payload.gen'
import { RelayDepsContext, useConnection, useRelay } from '@/hooks/useRelay'
import { RelayProvider } from '@/components/RelayProvider/RelayProvider'
import { until } from '@/helpers/__tests__/waitForAsyncWork'
import { CliPeer, FakeRelay } from '@/services/relaySession/__tests__/fakeRelay'
import { relayDeps } from '@/components/RelayProvider/__tests__/fakeRelayConnection'
import { storedPairing } from '@/services/pairingStore/__tests__/storedPairing'

const ADS = payloadFixtures['ads.snapshot']

let unmount: (() => void) | undefined

afterEach(() => {
  unmount?.()
  unmount = undefined
})

function Probe() {
  const connection = useConnection()
  const relay = useRelay()
  return (
    <>
      <p>state {connection.kind}</p>
      <button type="button" onClick={() => void relay.unpair()}>
        Unpair
      </button>
    </>
  )
}

async function renderReady() {
  const relay = new FakeRelay()
  const peer = await CliPeer.attach(relay)
  const queryClient = createQueryClient()
  const cleared: number[] = []
  const pairing = await storedPairing({ cliStaticPublicKey: peer.cli.staticPublic })
  const deps = relayDeps(relay, { loadPairing: async () => pairing, clearPairingOf: async () => void cleared.push(1) })
  const view = render(
    <QueryClientProvider client={queryClient}>
      <RelayDepsContext value={deps}>
        <RelayProvider>
          <Probe />
        </RelayProvider>
      </RelayDepsContext>
    </QueryClientProvider>,
  )
  unmount = view.unmount
  await until(() => relay.events !== undefined)
  relay.presence(true)
  await screen.findByText('state ready')
  return { peer, queryClient, cleared, user: userEvent.setup() }
}

describe('RelayProvider', () => {
  it('should unpair on the machine and in the browser', async () => {
    const { peer, queryClient, cleared, user } = await renderReady()
    queryClient.setQueryData(QUERY_KEYS.ads, ADS)

    await user.click(screen.getByRole('button', { name: 'Unpair' }))
    await screen.findByText('state unpaired')

    expect([peer.received.map((text) => (JSON.parse(text) as Payload).type), queryClient.getQueryData(QUERY_KEYS.ads), cleared]).toEqual([
      ['unpair'],
      undefined,
      [1],
    ])
  })
})
