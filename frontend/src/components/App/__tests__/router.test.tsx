import 'fake-indexeddb/auto'
import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { routes } from '@/components/App/router'
import { preloadLazyRoutes } from '@/__tests__/lazyRoutes'
import { renderRoutes } from '@/__tests__/renderWithProviders'

const LANDING_HEADLINE = 'jobranger checks Norwegian software and data engineering ads against your CV.'

describe('routes', () => {
  beforeAll(() => preloadLazyRoutes(routes))

  it('should give every landing nav link a section to land on', async () => {
    renderRoutes(routes, '/')

    const nav = await screen.findByRole('navigation', { name: 'Main' })

    for (const link of within(nav).getAllByRole('link')) expect(document.getElementById(link.getAttribute('href')?.slice(1) ?? '')).toBeInTheDocument()
  })

  it('should scroll to the section named in the URL after an earlier page load saved a position', async () => {
    sessionStorage.setItem('react-router-scroll-positions', JSON.stringify({ default: 500 }))
    const scrollTo = vi.spyOn(window, 'scrollTo')
    const scrollIntoView = vi.spyOn(Element.prototype, 'scrollIntoView')

    renderRoutes(routes, '/#faq')

    await screen.findByRole('heading', { level: 1 })
    expect(scrollIntoView.mock.contexts).toContain(document.getElementById('faq'))
    expect(scrollTo).not.toHaveBeenCalledWith(0, 500)
  })

  it.each([
    { from: '/', link: 'Setup walkthrough', title: 'Install' },
    { from: '/setup', link: 'Home', title: LANDING_HEADLINE },
  ])('should focus the new page heading without scrolling after $link from $from', async ({ from, link, title }) => {
    const user = userEvent.setup()
    const focus = vi.spyOn(HTMLElement.prototype, 'focus')
    renderRoutes(routes, from)

    await user.click((await screen.findAllByRole('link', { name: link })).at(-1) ?? document.body)

    const heading = await screen.findByRole('heading', { level: 1, name: title })
    await waitFor(() => expect(heading).toHaveFocus())
    expect(focus.mock.calls[focus.mock.contexts.indexOf(heading)]).toEqual([{ preventScroll: true }])
  })
})
