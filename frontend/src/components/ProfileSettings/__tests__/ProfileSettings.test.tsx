import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { ProfileSettings } from '@/components/ProfileSettings/ProfileSettings'

const PROFILE = payloadFixtures['profile.snapshot']

function renderProfile() {
  const onUpdate = vi.fn()
  render(
    <ProfileSettings profile={PROFILE} cvUpload={<p>CV slot</p>} onUpdate={onUpdate}>
      <p>Context slot</p>
    </ProfileSettings>,
  )
  return { onUpdate, user: userEvent.setup() }
}

describe('ProfileSettings', () => {
  it('should keep project ids when a project is added', async () => {
    const { onUpdate, user } = renderProfile()

    await user.type(screen.getByRole('textbox', { name: 'Projects' }), 'Booking API{Enter}')

    expect(onUpdate).toHaveBeenCalledExactlyOnceWith({
      projects: [
        { id: 'p1', name: 'Job scraper' },
        { id: null, name: 'Booking API' },
      ],
    })
  })
})
