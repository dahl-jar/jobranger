import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { PriceFields } from '@/components/ModelSettings/PriceFields'

const PRICE = payloadFixtures['config.snapshot'].model.price

function renderPrices() {
  const onChange = vi.fn()
  render(<PriceFields price={PRICE} onChange={onChange} />)
  return { onChange, user: userEvent.setup() }
}

describe('PriceFields', () => {
  it('should send both prices when one changes', async () => {
    const { onChange, user } = renderPrices()
    await user.clear(screen.getByLabelText('Input'))
    await user.type(screen.getByLabelText('Input'), '1.25')

    await user.tab()

    expect(onChange).toHaveBeenCalledExactlyOnceWith({ input_per_mtok: 1.25, output_per_mtok: PRICE.output_per_mtok })
  })
})
