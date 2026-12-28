import { cleanup, screen, waitFor } from '@testing-library/react'
import type { RouteObject } from 'react-router'
import { describe, expect, it } from 'vitest'
import { RouteError } from '@/components/RouteError/RouteError'
import { routeImport } from '@/helpers/routeImport'
import { renderRoutes } from '@/components/LanguageProvider/__tests__/pageWithLanguage'
import { blockStorage, IMPORT_FAILURE, stubLocation } from '@/helpers/__tests__/stubBrowserApis'

const TARGET = '/setup?step=2'
const NOT_LOADED = 'Could not load this page.'
const failedImport = routeImport(() => Promise.reject(new TypeError(IMPORT_FAILURE)))

function renderSetup(lazy: NonNullable<RouteObject['lazy']>) {
  return renderRoutes([{ ErrorBoundary: RouteError, children: [{ path: '/setup', lazy }] }], TARGET)
}

describe('RouteError', () => {
  it.each([
    {
      cause: 'the reload fails too',
      prepare: async (assign: ReturnType<typeof stubLocation>) => {
        renderSetup(failedImport)
        await waitFor(() => expect(assign).toHaveBeenCalledOnce())
        cleanup()
      },
      reloads: 1,
    },
    {
      cause: 'storage is blocked',
      prepare: () => {
        blockStorage('setItem')
      },
      reloads: 0,
    },
  ])('should stay on the error page when $cause', async ({ prepare, reloads }) => {
    const assign = stubLocation()
    await prepare(assign)

    renderSetup(failedImport)

    await screen.findByRole('heading', { level: 1, name: NOT_LOADED })
    expect(assign).toHaveBeenCalledTimes(reloads)
  })
})
