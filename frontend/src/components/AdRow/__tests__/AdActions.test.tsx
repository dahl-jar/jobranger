import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { AdActions } from '@/components/AdRow/AdActions'
import { DATED_AD } from '@/contract/__tests__/goldenPayloads'

describe('AdActions', () => {
  it.each([
    { adId: 'ad-1', label: 'Not for me', mark: 'not_for_me' },
    { adId: DATED_AD.id, label: 'I applied', mark: 'applied' },
    { adId: DATED_AD.id, label: 'Skip', mark: 'skipped' },
  ])('should send the picked mark for $label', async ({ adId, label, mark }) => {
    const user = userEvent.setup()
    const onMark = vi.fn()
    render(<AdActions adId={adId} mark={null} disabled={false} describedBy="title" onMark={onMark} onUnmark={vi.fn()} />)

    await user.click(screen.getByRole('button', { name: label }))

    expect(onMark).toHaveBeenCalledWith(adId, mark)
  })
})
