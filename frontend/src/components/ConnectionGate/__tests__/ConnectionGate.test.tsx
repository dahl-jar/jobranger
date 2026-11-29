import { QueryClientProvider } from '@tanstack/react-query'
import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { createMemoryRouter, RouterProvider, useLocation } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { createQueryClient } from '@/components/App/createQueryClient'
import { AddApplicationForm } from '@/components/ApplicationsScreen/AddApplicationForm'
import { disconnectedError } from '@/services/relayCommands/commandTracker'
import { QUERY_KEYS } from '@/constants/queryKeys'
import { type ConnectionState, type ConnectionStore, createConnectionStore } from '@/services/relayConnection/connectionStore'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { type Relay, RelayContext } from '@/hooks/useRelay'
import { ConnectionGate } from '@/components/ConnectionGate/ConnectionGate'
import { useEditsDisabled } from '@/hooks/useEditsDisabled'

function ListProbe() {
  return <p>{useEditsDisabled() ? 'list, edits off' : 'list, edits on'}</p>
}

function PairProbe() {
  const { state } = useLocation() as { state: { reason?: string } | null }
  return <p>pair page {state?.reason ?? 'no reason'}</p>
}

interface Rendered {
  unpair: ReturnType<typeof vi.fn>
  store: ConnectionStore
}

function renderGate(state: ConnectionState, { withList = false, page = <ListProbe /> } = {}): Rendered {
  const store = createConnectionStore()
  store.dispatch(state)
  const unpair = vi.fn(async () => undefined)
  const relay: Relay = { store, send: vi.fn(), unpair, retryNow: vi.fn() }
  const queryClient = createQueryClient()
  if (withList) queryClient.setQueryData(QUERY_KEYS.ads, payloadFixtures['ads.snapshot'])
  const router = createMemoryRouter(
    [
      {
        path: '/app/today',
        element: (
          <ConnectionGate>{page}</ConnectionGate>
        ),
      },
      { path: '/pair', element: <PairProbe /> },
    ],
    { initialEntries: ['/app/today'] },
  )
  render(
    <QueryClientProvider client={queryClient}>
      <RelayContext value={relay}>
        <RouterProvider router={router} />
      </RelayContext>
    </QueryClientProvider>,
  )
  return { unpair, store }
}

describe('ConnectionGate', () => {
  it('should send an unpaired browser to the pair page with the reason', async () => {
    renderGate({ kind: 'unpaired', reason: 'ticket' })

    expect(await screen.findByText('pair page ticket')).toBeInTheDocument()
  })

  it.each([
    ['the handshake', 'handshake', 'The connection check failed. Pair again.'],
    ['the machine key', 'cli_key', 'The connection check failed. Pair again.'],
    ['the browser key', 'unknown_device', "Your machine doesn't know this browser. Pair again."],
  ] as const)('should ask to pair again when %s check fails', (_, reason, text) => {
    renderGate({ kind: 'failed', reason })

    expect(screen.getByRole('heading').textContent).toBe(text)
  })

  it('should unpair once on Pair again', async () => {
    const { unpair } = renderGate({ kind: 'failed', reason: 'unknown_device' })

    await userEvent.click(screen.getByRole('button', { name: 'Pair again' }))

    expect(unpair).toHaveBeenCalledOnce()
  })

  it('should keep "Not saved" when the connection drops during a save', async () => {
    const user = userEvent.setup()
    let failSave: (error: Error) => void = () => undefined
    const pending = new Promise<void>((_, reject) => {
      failSave = reject
    })
    const page = <AddApplicationForm onAdd={() => pending} onCancel={vi.fn()} disabled={false} />
    const { store } = renderGate({ kind: 'ready' }, { withList: true, page })
    await user.type(screen.getByLabelText('Company'), 'Org Three AS')
    await user.click(screen.getByRole('button', { name: 'Add' }))

    await act(async () => {
      store.dispatch({ kind: 'connecting' })
      failSave(disconnectedError())
    })

    expect(screen.getByLabelText('Company')).toHaveValue('Org Three AS')
    expect(screen.getByRole('alert')).toHaveTextContent('Not saved: connection lost.')

    act(() => store.dispatch({ kind: 'machineOffline', lastSeen: undefined }))
    act(() => store.dispatch({ kind: 'ready' }))

    expect(screen.getByLabelText('Company')).toHaveValue('Org Three AS')
  })
})
