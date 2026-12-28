import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { QUERY_KEYS } from '@/constants/queryKeys'
import type { ApplicationsSnapshot, ApplicationStatus } from '@/contract/payload.gen'
import { heldSend, sentDrafts, SNAPSHOTS } from '@/hooks/__tests__/appPayloadMocks'
import { renderApp } from '@/components/App/__tests__/pairedApp'

const LISTED = SNAPSHOTS.applications.applications.find((application) => !application.removed)
const LISTED_ID = LISTED?.id ?? 0

function withStatus(snapshot: ApplicationsSnapshot, status: ApplicationStatus): ApplicationsSnapshot {
  return { ...snapshot, applications: snapshot.applications.map((application) => (application.id === LISTED_ID ? { ...application, status } : application)) }
}

describe('ApplicationsScreen', () => {
  it('should change a status at once while the machine saves it', async () => {
    const held = heldSend()
    const { user, queryClient } = renderApp('/app/applications', { send: held.send })
    await user.click(await screen.findByRole('button', { name: 'Status: Waiting' }))

    await user.click(screen.getByRole('menuitemradio', { name: 'Offer' }))

    expect([sentDrafts(held.send), queryClient.getQueryData(QUERY_KEYS.applications)]).toEqual([
      [{ type: 'application.update', v: 1, application_id: LISTED_ID, status: 'offer' }],
      withStatus(SNAPSHOTS.applications, 'offer'),
    ])
  })
})
