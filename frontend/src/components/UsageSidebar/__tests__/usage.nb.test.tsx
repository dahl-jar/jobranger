import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { UsageSidebar } from '@/components/UsageSidebar/UsageSidebar'
import { UsageTable } from '@/components/UsageTable/UsageTable'
import { usage } from '@/__tests__/usage.samples'
import { TODAY } from '@/__tests__/testClock'
import { expectNoEnglish } from '@/__tests__/findEnglishText'
import { renderNorwegian } from '@/__tests__/renderWithProviders'

describe('usage in bokmål', () => {
  it.each([
    { name: 'a monthly limit and recent runs', limit: 5, snapshot: usage },
    { name: 'a monthly limit and no recent runs', limit: 5, snapshot: { ...usage, days: [] } },
    { name: 'no monthly limit and recent runs', limit: null, snapshot: usage },
    { name: 'no monthly limit and no recent runs', limit: null, snapshot: { ...usage, days: [] } },
  ])('should show the sidebar and the table with $name without English text', async ({ limit, snapshot }) => {
    renderNorwegian(
      <>
        <UsageSidebar usage={snapshot} today={TODAY} monthlyLimitUsd={limit} />
        <UsageTable usage={snapshot} today={TODAY} />
      </>,
    )

    expect(await screen.findByRole('heading', { name: 'AI-bruk' })).toBeInTheDocument()
    expect(await screen.findByText(/^Denne måneden/)).toBeInTheDocument()
    expectNoEnglish()
  })
})
