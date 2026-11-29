import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { ContextSnapshot, ErrorMessage } from '@/contract/payload.gen'
import { AboutYou } from '@/components/AboutYou/AboutYou'

const CONTEXT = payloadFixtures['context.snapshot']

function renderAbout(context: ContextSnapshot = CONTEXT, errorCode?: ErrorMessage['code']) {
  const onSave = vi.fn()
  render(<AboutYou context={context} errorCode={errorCode} onSave={onSave} />)
  return { onSave, user: userEvent.setup() }
}

describe('AboutYou', () => {
  it.each([
    { limit: CONTEXT.about_limit, typed: ' Built a booking API.  ', saved: `${CONTEXT.about} Built a booking API.` },
    { limit: CONTEXT.about.length + 1, typed: '!', saved: `${CONTEXT.about}!` },
  ])('should send the changed text when the field loses focus with limit $limit', async ({ limit, typed, saved }) => {
    const { onSave, user } = renderAbout({ ...CONTEXT, about_limit: limit })
    await user.type(screen.getByLabelText('About you'), typed)

    await user.tab()

    expect(onSave).toHaveBeenCalledExactlyOnceWith(saved)
  })

  it('should say when notes and documents are full', () => {
    renderAbout(CONTEXT, 'context_full')

    expect(screen.getByRole('alert')).toHaveTextContent('Your notes and documents are full. Remove a document first.')
  })
})
