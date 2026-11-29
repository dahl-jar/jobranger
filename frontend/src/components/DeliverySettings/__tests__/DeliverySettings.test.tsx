import { fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { ConfigPatch, ConfigSnapshot } from '@/contract/payload.gen'
import { applyConfigPatch } from '@/helpers/applyConfigPatch'
import { DeliverySettings } from '@/components/DeliverySettings/DeliverySettings'

const CONFIG = payloadFixtures['config.snapshot']
const NO_EMAIL = payloadFixtures['config.snapshot.empty']
const EMAIL_ONLY = { ...CONFIG, notify: { ...CONFIG.notify, website: false } }
const KEEP_ONE = 'Keep at least one way to get matches.'
const NAV_ONLY = { ...CONFIG, sources: { nav: true, employers: false, finn: false, linkedin: false } }

function renderDelivery(config: ConfigSnapshot = CONFIG) {
  const onPatch = vi.fn()
  render(<DeliverySettings config={config} onPatch={onPatch} />)
  return { onPatch, user: userEvent.setup() }
}

function OptimisticDelivery({ initial, onPatch }: { initial: ConfigSnapshot; onPatch: (patch: ConfigPatch) => void }) {
  const [config, setConfig] = useState<ConfigSnapshot>(initial)
  return (
    <DeliverySettings
      config={config}
      onPatch={(patch) => {
        onPatch(patch)
        setConfig((current) => applyConfigPatch(current, patch))
      }}
    />
  )
}

function renderOptimistic(initial: ConfigSnapshot = CONFIG) {
  const onPatch = vi.fn()
  render(<OptimisticDelivery initial={initial} onPatch={onPatch} />)
  return { onPatch, user: userEvent.setup() }
}

describe('DeliverySettings', () => {
  it('should send the email toggle clicked right after an address edit', async () => {
    const { onPatch, user } = renderOptimistic({ ...CONFIG, notify: { website: true, email: { on: false, address: 'user@example.com' } } })
    await user.clear(screen.getByLabelText('Address'))
    await user.type(screen.getByLabelText('Address'), 'other@example.com')

    await user.click(screen.getByRole('checkbox', { name: 'Send me the daily list by email' }))

    expect(onPatch.mock.calls).toEqual([[{ notify: { email: { address: 'other@example.com' } } }], [{ notify: { email: { on: true } } }]])
  })

  it.each([
    ['Add a run time', ['08:00', '15:00', '17:00']],
    ['Remove run time 2', ['08:00']],
  ])('should send the edited run times with %s clicked right after an edit', async (button, times) => {
    const { onPatch, user } = renderOptimistic()
    await user.click(screen.getByLabelText('Run time 1'))
    fireEvent.change(screen.getByLabelText('Run time 1'), { target: { value: '08:00' } })

    await user.click(screen.getByRole('button', { name: button }))

    expect(onPatch).toHaveBeenLastCalledWith({ schedule: { times } })
  })

  it.each([
    { config: EMAIL_ONLY, toggle: 'Send me the daily list by email' },
    { config: NO_EMAIL, toggle: 'Show matches on this website' },
  ])('should refuse to turn off $toggle when it is the last way to get matches', async ({ config, toggle }) => {
    const { onPatch, user } = renderDelivery(config)

    await user.click(screen.getByRole('checkbox', { name: toggle }))

    expect(onPatch).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent(KEEP_ONE)
  })

  it('should keep at least one source on', async () => {
    const { onPatch, user } = renderDelivery(NAV_ONLY)

    await user.click(screen.getByRole('checkbox', { name: 'NAV' }))

    expect(onPatch).not.toHaveBeenCalled()
    expect(screen.getByRole('alert')).toHaveTextContent('Keep at least one source on.')
  })

  it('should show new run times from the machine', () => {
    const { rerender } = render(<DeliverySettings config={CONFIG} onPatch={vi.fn()} />)

    rerender(<DeliverySettings config={{ ...CONFIG, schedule: { ...CONFIG.schedule, times: ['06:00'] } }} onPatch={vi.fn()} />)

    expect(screen.getByLabelText('Run time 1')).toHaveValue('06:00')
    expect(screen.queryByLabelText('Run time 2')).not.toBeInTheDocument()
  })
})
