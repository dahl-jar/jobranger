import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { ConfigSnapshot, ModelsSnapshot } from '@/contract/payload.gen'
import { ModelSettings } from '@/components/ModelSettings/ModelSettings'

const CONFIG = payloadFixtures['config.snapshot']
const MODELS = payloadFixtures['models.snapshot']
const USAGE = payloadFixtures['usage.snapshot']
const KEY = payloadFixtures['key.replace'].key

function renderModel({ config = CONFIG, models = MODELS }: { config?: ConfigSnapshot; models?: ModelsSnapshot } = {}) {
  const handlers = { onSelectModel: vi.fn(), onReplaceKey: vi.fn(), onPatch: vi.fn() }
  const view = (shown: ConfigSnapshot) => <ModelSettings config={shown} models={models} usage={USAGE} usageTable={<p>Usage table</p>} {...handlers} />
  const { rerender } = render(view(config))
  return { ...handlers, user: userEvent.setup(), rerenderConfig: (shown: ConfigSnapshot) => rerender(view(shown)) }
}

describe('ModelSettings', () => {
  it('should close the key form when another provider is picked', async () => {
    const { user } = renderModel()
    await user.click(screen.getByRole('button', { name: 'Replace key' }))

    await user.click(screen.getByRole('radio', { name: 'OpenAI' }))

    expect(screen.queryByLabelText('New API key')).not.toBeInTheDocument()
  })

  it('should send a first key for a provider without one', async () => {
    const { onReplaceKey, user } = renderModel()
    await user.click(screen.getByRole('radio', { name: 'OpenRouter' }))
    await user.type(screen.getByLabelText('New API key'), KEY)

    await user.click(screen.getByRole('button', { name: 'Save key' }))

    expect(onReplaceKey).toHaveBeenCalledExactlyOnceWith('openrouter', KEY)
  })
})
