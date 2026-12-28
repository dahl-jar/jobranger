import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { ApplicationsSummary } from '@/components/ApplicationsSummary/ApplicationsSummary'
import { foundApplication, removedApplication } from '@/components/ApplicationsScreen/__tests__/sampleApplications'
import { pinTimeZone, TODAY } from '@/helpers/__tests__/testClock'
import type { ApplicationStatus } from '@/contract/payload.gen'

const withStatus = (status: ApplicationStatus, id: number) => ({ ...foundApplication, id, status })

describe('ApplicationsSummary', () => {
  pinTimeZone()

  it('should count offers and accepted ones as interviews', () => {
    render(
      <ApplicationsSummary
        applications={[withStatus('waiting', 1), withStatus('interview', 2), withStatus('offer', 3), withStatus('accepted', 4), withStatus('rejected', 5), removedApplication]}
        today={TODAY}
      />,
    )

    expect(screen.getByRole('img')).toHaveAccessibleName('1 waiting, 1 rejected, 3 interviews')
    expect(screen.getByText('Interviews').nextElementSibling).toHaveTextContent('3')
  })
})
