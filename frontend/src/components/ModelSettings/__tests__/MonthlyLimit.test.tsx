import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { MonthlyLimit } from '@/components/ModelSettings/MonthlyLimit'

const LIMIT_USD = payloadFixtures['config.snapshot'].model.monthly_limit_usd
const MONTH_USD = payloadFixtures['usage.snapshot'].month_usd

describe('MonthlyLimit', () => {
  it.each([
    { pick: '$5.00', sent: 5 },
    { pick: 'No limit', sent: null },
  ])('should send $sent when $pick is picked', async ({ pick, sent }) => {
    const user = userEvent.setup()
    const onChange = vi.fn()
    render(<MonthlyLimit limitUsd={LIMIT_USD} monthUsd={MONTH_USD} onChange={onChange} />)

    await user.click(screen.getByRole('radio', { name: pick }))

    expect(onChange).toHaveBeenCalledExactlyOnceWith(sent)
  })
})
