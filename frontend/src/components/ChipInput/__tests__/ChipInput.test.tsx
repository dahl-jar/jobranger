import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ChipInput } from '@/components/ChipInput/ChipInput'

const PLACES = ['Oslo', 'Bergen', 'Tromsø']

function renderPlaces() {
  const onChange = vi.fn<(items: string[]) => void>()
  render(<ChipInput id="places" label="Places" items={PLACES} onChange={onChange} />)
  return { onChange, input: screen.getByLabelText<HTMLInputElement>('Places') }
}

describe('ChipInput', () => {
  it('should add the draft when the input loses focus', async () => {
    const user = userEvent.setup()
    const { onChange, input } = renderPlaces()

    await user.type(input, 'Bodø')
    await user.tab()

    expect(onChange.mock.calls).toEqual([[[...PLACES, 'Bodø']]])
  })
})
