import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { sentDrafts, SNAPSHOTS } from '@/hooks/__tests__/appPayloadMocks'
import { renderApp } from '@/components/App/__tests__/pairedApp'

const UNMARKED_ID = SNAPSHOTS.ads.active.find((ad) => ad.mark === null)?.id ?? ''

function linkPath(adId: string, action: string): string {
  return `/app/ad?id=${encodeURIComponent(adId)}&action=${action}`
}

describe('AdDetailPage', () => {
  it('should send one ad.mark when the email link choice is clicked', async () => {
    const { send, user } = renderApp(linkPath(UNMARKED_ID, 'not_for_me'))
    const choice = await screen.findByRole('button', { name: 'Mark as not for me' })
    expect(sentDrafts(send)).toEqual([])

    await user.click(choice)

    await screen.findByText('Marked as not for me.')
    expect(sentDrafts(send)).toEqual([{ type: 'ad.mark', v: 1, ad_id: UNMARKED_ID, mark: 'not_for_me' }])
  })
})
