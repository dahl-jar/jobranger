import { act, screen, waitFor } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { savePendingDeepLink, takePendingDeepLink } from '@/helpers/adDeepLink'
import { deepLinkPath, detailPath } from '@/helpers/adPaths'
import { SNAPSHOTS } from '@/hooks/__tests__/appPayloadMocks'
import { renderApp } from '@/components/App/__tests__/pairedApp'

const UNMARKED_ID = SNAPSHOTS.ads.active.find((ad) => ad.mark === null)?.id ?? ''
const LINK_PATH = deepLinkPath({ adId: UNMARKED_ID, action: 'applied' })

describe('AppShell', () => {
  it('should keep an email link once a loading browser turns out unpaired', async () => {
    const { store } = renderApp(LINK_PATH, { state: { kind: 'loading' } })
    await screen.findByRole('banner')

    act(() => store.dispatch({ kind: 'unpaired', reason: undefined }))

    await waitFor(() => expect(takePendingDeepLink()).toBe(LINK_PATH))
  })

  it('should open a kept email link once the app opens paired', async () => {
    savePendingDeepLink(LINK_PATH)
    const { router } = renderApp('/app/today')

    await waitFor(() => expect(`${router.state.location.pathname}${router.state.location.search}`).toBe(detailPath(UNMARKED_ID)))
  })
})
