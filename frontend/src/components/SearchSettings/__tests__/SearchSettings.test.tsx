import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { ConfigSnapshot } from '@/contract/payload.gen'
import { SearchSettings } from '@/components/SearchSettings/SearchSettings'

const CONFIG = payloadFixtures['config.snapshot']
const TWENTY_PLACES = Array.from({ length: 20 }, (_, index) => `Place ${index + 1}`)
const ALL_LEVELS: ConfigSnapshot['targets']['levels'] = ['junior', 'mid', 'senior', 'lead', 'none']

function renderSearch(config: ConfigSnapshot = CONFIG) {
  const onPatch = vi.fn()
  render(<SearchSettings config={config} onPatch={onPatch} />)
  return { onPatch, user: userEvent.setup() }
}

function withTargets(targets: Partial<ConfigSnapshot['targets']>): ConfigSnapshot {
  return { ...CONFIG, targets: { ...CONFIG.targets, ...targets } }
}

describe('SearchSettings', () => {
  it.each([
    { name: 'the roles without an unticked role', config: CONFIG, click: () => screen.getByRole('checkbox', { name: 'Backend' }), patch: { subfields: ['data_engineering'] } },
    { name: 'every level when All is ticked', config: CONFIG, click: () => within(screen.getByRole('region', { name: 'Level' })).getByRole('checkbox', { name: 'All' }), patch: { levels: ALL_LEVELS } },
    { name: 'no levels when All is unticked', config: withTargets({ levels: ALL_LEVELS }), click: () => within(screen.getByRole('region', { name: 'Level' })).getByRole('checkbox', { name: 'All' }), patch: { levels: [] } },
  ])('should send $name', async ({ config, click, patch }) => {
    const { onPatch, user } = renderSearch(config)

    await user.click(click())

    expect(onPatch).toHaveBeenCalledExactlyOnceWith({ targets: patch })
  })

  it('should refuse a 21st place', async () => {
    const { onPatch, user } = renderSearch(withTargets({ places: TWENTY_PLACES }))

    await user.type(screen.getByRole('textbox', { name: 'Places' }), 'Bodø{Enter}')

    expect(onPatch).not.toHaveBeenCalled()
    expect(screen.getByText('At most 20 places.')).toBeInTheDocument()
  })

  it('should accept a pasted place of exactly 80 characters', async () => {
    const { onPatch, user } = renderSearch()
    await user.click(screen.getByRole('textbox', { name: 'Places' }))

    await user.paste(`${'x'.repeat(80)},`)

    expect(onPatch).toHaveBeenCalledExactlyOnceWith({ targets: { places: ['Bergen', 'Oslo', 'x'.repeat(80)] } })
  })

  it('should refuse a pasted place over 80 characters', async () => {
    const { onPatch, user } = renderSearch()
    await user.click(screen.getByRole('textbox', { name: 'Places' }))

    await user.paste(`${'x'.repeat(81)},`)

    expect(onPatch).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('A place has at most 80 characters.')
  })
})
