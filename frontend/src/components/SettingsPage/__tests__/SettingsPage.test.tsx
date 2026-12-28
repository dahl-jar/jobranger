import { act, screen } from '@testing-library/react'
import { describe, expect, it, onTestFinished } from 'vitest'
import { QUERY_KEYS } from '@/constants/queryKeys'
import type { ConfigSnapshot } from '@/contract/payload.gen'
import { heldSend, sentDrafts, SNAPSHOTS } from '@/hooks/__tests__/appPayloadMocks'
import { renderApp } from '@/components/App/__tests__/pairedApp'
import { drainTurns } from '@/helpers/__tests__/waitForAsyncWork'

const MACHINE_CONFIG: ConfigSnapshot = { ...SNAPSHOTS.config, targets: { ...SNAPSHOTS.config.targets, levels: ['lead'] } }

function cachedConfig(queryClient: ReturnType<typeof renderApp>['queryClient']): ConfigSnapshot | undefined {
  return queryClient.getQueryData<ConfigSnapshot>(QUERY_KEYS.config)
}

describe('SettingsPage', () => {
  it.each([
    { name: 'a newer config from the machine', machineConfig: MACHINE_CONFIG, levels: ['lead'] },
    { name: 'the old config when the machine sends none', machineConfig: undefined, levels: SNAPSHOTS.config.targets.levels },
  ])('should keep $name when an earlier change fails', async ({ machineConfig, levels }) => {
    const held = heldSend()
    const { user, queryClient } = renderApp('/app/settings/search', { send: held.send })
    await user.click(await screen.findByRole('checkbox', { name: 'Senior' }))
    expect([sentDrafts(held.send), cachedConfig(queryClient)?.targets.levels]).toEqual([
      [{ type: 'config.update', v: 1, patch: { targets: { levels: ['junior', 'mid', 'senior'] } } }],
      ['junior', 'mid', 'senior'],
    ])
    if (machineConfig) act(() => queryClient.setQueryData(QUERY_KEYS.config, machineConfig))

    act(() => held.reject())

    expect(await screen.findByText('Not saved: Run times must be at least 2 hours apart')).toBeInTheDocument()
    expect(cachedConfig(queryClient)?.targets.levels).toEqual(levels)
  })

  it('should say Saved with the recheck line after the machine saves', async () => {
    const { user } = renderApp('/app/settings/search')

    await user.click(await screen.findByRole('checkbox', { name: 'Senior' }))

    expect(await screen.findByText('Saved')).toHaveTextContent('SavedRechecks 37 ads on the next run, up to about $0.12')
  })

  it('should unpair through the relay from Connection', async () => {
    const { user, unpair } = renderApp('/app/settings/connection')
    await user.click(await screen.findByRole('button', { name: 'Unpair' }))

    await user.click(screen.getByRole('button', { name: 'Yes, unpair' }))

    expect(unpair).toHaveBeenCalledOnce()
  })

  it('should warn that this browser may clear the pairing', async () => {
    Object.defineProperty(navigator, 'storage', { configurable: true, value: { persisted: async () => false } })
    onTestFinished(() => {
      Reflect.deleteProperty(navigator, 'storage')
    })

    renderApp('/app/settings/connection')

    expect(await screen.findByText('This browser may clear the pairing after 7 days without a visit.')).toBeInTheDocument()
  })

  it('should not warn when the browser keeps the pairing', async () => {
    Object.defineProperty(navigator, 'storage', { configurable: true, value: { persisted: async () => true } })
    onTestFinished(() => {
      Reflect.deleteProperty(navigator, 'storage')
    })

    renderApp('/app/settings/connection')

    await screen.findByRole('button', { name: 'Unpair' })
    await act(() => drainTurns())

    expect(screen.queryByText(/may clear the pairing/)).toBeNull()
  })
})
