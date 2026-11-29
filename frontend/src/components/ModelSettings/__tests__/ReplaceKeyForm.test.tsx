import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import { ReplaceKeyForm } from '@/components/ModelSettings/ReplaceKeyForm'

const KEY = payloadFixtures['key.replace'].key

function renderForm() {
  render(<ReplaceKeyForm focusOnOpen={false} onSave={vi.fn()} onCancel={vi.fn()} />)
}

describe('ReplaceKeyForm', () => {
  it('should keep the typed key out of the page markup', async () => {
    const user = userEvent.setup()
    renderForm()

    await user.type(screen.getByLabelText('New API key'), KEY)

    expect(document.body.innerHTML).not.toContain(KEY)
    expect(screen.getByLabelText('New API key')).toHaveAttribute('autocomplete', 'new-password')
  })

  it('should keep the page in place when the key form is sent', () => {
    renderForm()

    const notPrevented = fireEvent.submit(screen.getByRole('button', { name: 'Save key' }))

    expect(notPrevented).toBe(false)
  })
})
