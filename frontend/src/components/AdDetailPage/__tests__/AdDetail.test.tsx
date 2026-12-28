import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'
import { AdDetail } from '@/components/AdDetailPage/AdDetail'
import { ADS_SNAPSHOT, CONFIG_SNAPSHOT, DATED_AD } from '@/contract/__tests__/goldenPayloads'

describe('AdDetail', () => {
  it("should link Open on source to the ad's own URL", () => {
    render(
      <MemoryRouter>
        <AdDetail
          ad={DATED_AD}
          today={ADS_SNAPSHOT.as_of}
          roles={CONFIG_SNAPSHOT.roles}
          from={undefined}
          disabled={false}
          error={undefined}
          onMark={vi.fn()}
          onUnmark={vi.fn()}
        />
      </MemoryRouter>,
    )

    const link = screen.getByRole('link', { name: 'Open on FINN' })

    expect(link).toHaveAttribute('href', DATED_AD.url)
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  })
})
