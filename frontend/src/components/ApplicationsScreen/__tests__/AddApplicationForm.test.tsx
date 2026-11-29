import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { AddApplicationForm } from '@/components/ApplicationsScreen/AddApplicationForm'
import { payloadFixtures } from '@/contract/fixtures.gen'

const created = payloadFixtures['application.create']

function renderForm(onAdd = vi.fn().mockResolvedValue(undefined), disabled = false) {
  render(<AddApplicationForm onAdd={onAdd} onCancel={vi.fn()} disabled={disabled} />)
  return onAdd
}

describe('AddApplicationForm', () => {
  it('should send once while the machine has not answered', async () => {
    const user = userEvent.setup()
    const onAdd = renderForm(vi.fn().mockReturnValue(new Promise<void>(() => undefined)))
    await user.type(screen.getByLabelText('Company'), created.company)

    await user.click(screen.getByRole('button', { name: 'Add' }))
    await user.click(screen.getByRole('button', { name: 'Adding...' }))

    expect(onAdd).toHaveBeenCalledOnce()
  })
})
