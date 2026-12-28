import { screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import { stubLocation } from '@/helpers/__tests__/stubBrowserApis'

const PRELOAD_ERROR = 'vite:preloadError'
const FOREIGN_PATH = '//evil.example/x'

describe('main', () => {
  const preloadListeners: EventListenerOrEventListenerObject[] = []
  const addListener = window.addEventListener.bind(window)

  beforeEach(() => {
    vi.resetModules()
    vi.stubGlobal('PerformanceNavigationTiming', class {})
    document.body.innerHTML = '<div id="root"></div>'
    vi.spyOn(window, 'addEventListener').mockImplementation((type: string, listener: EventListenerOrEventListenerObject | null, options?: boolean | AddEventListenerOptions) => {
      if (listener === null) return
      if (type === PRELOAD_ERROR) preloadListeners.push(listener)
      addListener(type, listener, options)
    })
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    for (const listener of preloadListeners.splice(0)) window.removeEventListener(PRELOAD_ERROR, listener)
  })

  it('should keep the reload on this site when the path starts with two slashes', async () => {
    const { origin } = window.location
    window.history.replaceState(null, '', `${origin}${FOREIGN_PATH}`)
    onTestFinished(() => {
      window.history.replaceState(null, '', '/')
    })
    await import('@/main')
    await screen.findByRole('heading', { level: 1 })
    const assign = stubLocation()

    window.dispatchEvent(new Event(PRELOAD_ERROR, { cancelable: true }))

    expect(assign).toHaveBeenCalledWith(`${origin}${FOREIGN_PATH}`)
  })

  it('should load the page once when a chunk failure after a reload is reported twice', async () => {
    await import('@/main')
    await screen.findByRole('heading', { level: 1 })
    const assign = stubLocation()
    const afterReload = new TypeError('Importing a module script failed.')
    const report = (payload: Error) => window.dispatchEvent(Object.assign(new Event(PRELOAD_ERROR, { cancelable: true }), { payload }))
    report(new TypeError('Importing a module script failed.'))

    report(afterReload)
    report(afterReload)

    expect(assign).toHaveBeenCalledOnce()
  })
})
