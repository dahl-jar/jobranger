import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { MonthlyLimit } from '@/components/ModelSettings/MonthlyLimit'

const LIMIT_USD = payloadFixtures['config.snapshot'].model.monthly_limit_usd
const MONTH_USD = payloadFixtures['usage.snapshot'].month_usd

it('should send null when No limit is picked', async () => {
  const user = userEvent.setup()
  const onChange = vi.fn()
  render(<MonthlyLimit limitUsd={LIMIT_USD} monthUsd={MONTH_USD} onChange={onChange} />)

  await user.click(screen.getByRole('radio', { name: 'No limit' }))

  expect(onChange).toHaveBeenCalledExactlyOnceWith(null)
})
