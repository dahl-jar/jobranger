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
    { name: 'the roles with a newly ticked role', config: CONFIG, click: () => screen.getByRole('checkbox', { name: 'Frontend' }), patch: { subfields: ['backend', 'data_engineering', 'frontend'] } },
    { name: 'the roles without an unticked role', config: CONFIG, click: () => screen.getByRole('checkbox', { name: 'Backend' }), patch: { subfields: ['data_engineering'] } },
    { name: 'the levels with a newly ticked level', config: CONFIG, click: () => screen.getByRole('checkbox', { name: 'Senior' }), patch: { levels: ['junior', 'mid', 'senior'] } },
    { name: 'every level when All is ticked', config: CONFIG, click: () => within(screen.getByRole('region', { name: 'Level' })).getByRole('checkbox', { name: 'All' }), patch: { levels: ALL_LEVELS } },
    { name: 'no levels when All is unticked', config: withTargets({ levels: ALL_LEVELS }), click: () => within(screen.getByRole('region', { name: 'Level' })).getByRole('checkbox', { name: 'All' }), patch: { levels: [] } },
    { name: 'the experience bands with a newly ticked band', config: CONFIG, click: () => screen.getByRole('checkbox', { name: '3–6 years' }), patch: { years: ['0-1', '1-3', '3-6'] } },
    { name: "the master's limit", config: CONFIG, click: () => screen.getByRole('checkbox', { name: "Hide ads that require a master's" }), patch: { hide_masters: false } },
    { name: 'Open to moving when places are set', config: CONFIG, click: () => screen.getByRole('checkbox', { name: 'Open to moving' }), patch: { relocate: true } },
  ])('should send $name', async ({ config, click, patch }) => {
    const { onPatch, user } = renderSearch(config)

    await user.click(click())

    expect(onPatch).toHaveBeenCalledExactlyOnceWith({ targets: patch })
  })

  it('should cap a place at 80 characters', () => {
    renderSearch()

    expect(screen.getByRole('textbox', { name: 'Places' })).toHaveAttribute('maxlength', '80')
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

  it('should not mention the place limit under it', () => {
    renderSearch()

    expect(screen.queryByText(/^At most/)).not.toBeInTheDocument()
  })

  it('should refuse a pasted place over 80 characters', async () => {
    const { onPatch, user } = renderSearch()
    await user.click(screen.getByRole('textbox', { name: 'Places' }))

    await user.paste(`${'x'.repeat(81)},`)

    expect(onPatch).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('A place has at most 80 characters.')
  })
})
