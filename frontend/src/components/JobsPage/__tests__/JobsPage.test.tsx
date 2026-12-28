import { act, screen, waitFor, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { QUERY_KEYS } from '@/constants/queryKeys'
import type { ConfigSnapshot } from '@/contract/payload.gen'
import { heldSend, sentDrafts, SNAPSHOTS } from '@/hooks/__tests__/appPayloadMocks'
import { renderApp } from '@/components/App/__tests__/pairedApp'

const UNMARKED = SNAPSHOTS.ads.active.find((ad) => ad.mark === null) ?? SNAPSHOTS.ads.active[0]
const UNMARKED_ID = UNMARKED?.id ?? ''
const UNMARKED_TITLE = UNMARKED?.title ?? ''

function row(title: string): HTMLElement {
  const heading = screen.getByRole('link', { name: title })
  const article = heading.closest('article')
  if (article === null) throw new Error(`no ad row for ${title}`)
  return article
}

describe('JobsPage', () => {
  it.each([
    { role: 'Frontend', subfields: ['backend', 'frontend', 'data_engineering'] },
    { role: 'Backend', subfields: ['data_engineering'] },
  ])('should save a role change from the sidebar as a targets patch with $role toggled', async ({ role, subfields }) => {
    const { user, send, queryClient } = renderApp('/app/today')
    const sidebar = await screen.findByRole('complementary', { name: 'Your search' })

    await user.click(within(sidebar).getByRole('checkbox', { name: role }))

    expect([sentDrafts(send), queryClient.getQueryData<ConfigSnapshot>(QUERY_KEYS.config)?.targets.subfields]).toEqual([
      [{ type: 'config.update', v: 1, patch: { targets: { subfields } } }],
      subfields,
    ])
  })

  it('should show the refusal once a dropped ad is back in the list', async () => {
    const held = heldSend()
    const { user, queryClient } = renderApp('/app/active', { send: held.send })
    await screen.findByRole('link', { name: UNMARKED_TITLE })
    await user.click(within(row(UNMARKED_TITLE)).getByRole('button', { name: 'Skip' }))
    act(() => queryClient.setQueryData(QUERY_KEYS.ads, { ...SNAPSHOTS.ads, active: SNAPSHOTS.ads.active.filter((ad) => ad.id !== UNMARKED_ID) }))
    act(() => held.reject())
    await waitFor(() => expect(queryClient.isMutating()).toBe(0))

    act(() => queryClient.setQueryData(QUERY_KEYS.ads, SNAPSHOTS.ads))

    await screen.findByRole('link', { name: UNMARKED_TITLE })
    expect(within(row(UNMARKED_TITLE)).getByRole('alert')).toBeInTheDocument()
  })

  it('should show the refusal of an email link mark confirmed while the ad was gone', async () => {
    const held = heldSend()
    const { user, queryClient } = renderApp(`/app/ad?id=${encodeURIComponent(UNMARKED_ID)}&action=applied`, { send: held.send })
    const choice = await screen.findByRole('button', { name: 'Mark as applied' })
    act(() => queryClient.setQueryData(QUERY_KEYS.ads, { ...SNAPSHOTS.ads, active: SNAPSHOTS.ads.active.filter((ad) => ad.id !== UNMARKED_ID) }))
    await user.click(choice)
    act(() => queryClient.setQueryData(QUERY_KEYS.ads, SNAPSHOTS.ads))

    act(() => held.reject())

    expect(await screen.findByRole('alert')).toHaveTextContent('Not saved: Run times must be at least 2 hours apart')
  })
})
