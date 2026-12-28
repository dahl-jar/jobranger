import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { UsageSidebar } from '@/components/UsageSidebar/UsageSidebar'
import { UsageTable } from '@/components/UsageTable/UsageTable'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { TODAY } from '@/helpers/__tests__/testClock'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegian } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const usage = payloadFixtures['usage.snapshot']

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
