import { act, fireEvent, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { Outlet } from 'react-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApplicationPanel } from '@/components/ApplicationsScreen/ApplicationPanel'
import { ApplicationsTable } from '@/components/ApplicationsScreen/ApplicationsTable'
import { foundApplication, handApplication } from '@/components/ApplicationsScreen/__tests__/sampleApplications'
import { pinTimeZone, TODAY } from '@/helpers/__tests__/testClock'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { Application } from '@/contract/payload.gen'
import { renderRoutes } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const SEARCH = '?sort=company.asc'
const roles = payloadFixtures['config.snapshot'].roles

function stubDialog() {
  Object.defineProperty(HTMLDialogElement.prototype, 'showModal', {
    configurable: true,
    value(this: HTMLDialogElement) {
      this.setAttribute('open', '')
    },
  })
  Object.defineProperty(HTMLDialogElement.prototype, 'close', {
    configurable: true,
    value(this: HTMLDialogElement) {
      this.removeAttribute('open')
    },
  })
}

function unstubDialog() {
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'showModal')
  Reflect.deleteProperty(HTMLDialogElement.prototype, 'close')
}

function renderPanel(application: Application = foundApplication, editsDisabled = false) {
  const handlers = { onStatusChange: vi.fn(), onNoteChange: vi.fn(), onRemove: vi.fn() }
  const view = renderRoutes(
    [
      {
        path: '/app/applications',
        element: (
          <>
            <ApplicationsTable
              applications={[foundApplication, handApplication]}
              sort={{ key: 'company', dir: 'asc' }}
              today={TODAY}
              editsDisabled={false}
              onSort={vi.fn()}
              onOpen={vi.fn()}
              onStatusChange={vi.fn()}
            />
            <Outlet />
          </>
        ),
        children: [
          {
            path: ':applicationId',
            element: <ApplicationPanel application={application} today={TODAY} roles={roles} editsDisabled={editsDisabled} {...handlers} />,
          },
        ],
      },
    ],
    `/app/applications/${application.id}${SEARCH}`,
  )
  return { ...view, ...handlers, dialog: screen.getByRole('dialog') }
}

const pressEscape = (dialog: HTMLElement) => fireEvent(dialog, new Event('cancel', { cancelable: true }))

describe('ApplicationPanel', () => {
  pinTimeZone()

  beforeEach(stubDialog)
  afterEach(unstubDialog)

  it.each([
    { name: 'browser Back', close: (view: ReturnType<typeof renderPanel>) => act(() => view.router.navigate('/app/applications')) },
    { name: 'Escape', close: (view: ReturnType<typeof renderPanel>) => pressEscape(view.dialog) },
  ])('should save a changed note once when the panel closes through $name', async ({ close }) => {
    const user = userEvent.setup()
    const view = renderPanel()
    await user.type(screen.getByLabelText('Note'), 'Back button note')

    await close(view)

    expect(view.onNoteChange).toHaveBeenCalledExactlyOnceWith(foundApplication.id, 'Back button note')
  })
})
