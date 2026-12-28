import { screen } from '@testing-library/react'
import { describe, it } from 'vitest'
import { routes } from '@/components/App/router'
import { demoSnapshots } from '@/components/DemoLayout/demoSnapshots'
import { nb } from '@/displayText/nb'
import { stubDialogs } from '@/components/DemoLayout/__tests__/stubDialogs'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegianRoutes } from '@/components/LanguageProvider/__tests__/pageWithLanguage'
import { warmRoutes } from '@/components/App/__tests__/warmRoutes'

const SAMPLE = demoSnapshots('nb', nb)
const MACHINE_TEXTS = [
  ...SAMPLE.ads.active.flatMap((ad) => [ad.company, ad.title, ad.place]),
  ...SAMPLE.ads.hidden.flatMap((ad) => [ad.company, ad.title]),
  ...SAMPLE.ads.closed.flatMap((ad) => [ad.company, ad.title]),
  ...SAMPLE.applications.applications.flatMap((application) => [application.company, application.title]),
  ...SAMPLE.models.providers.flatMap((provider) => provider.models.map((model) => model.name)),
]

describe('app views in bokmål', () => {
  stubDialogs()
  warmRoutes(routes)

  it.each([
    '/',
    '/demo/today',
    '/demo/active',
    '/demo/hidden',
    '/demo/hidden?reason=years',
    '/demo/closed',
    '/demo/all',
    '/demo/ad?id=nav-havbris',
    '/demo/ad?id=nav-missing',
    '/demo/applications',
    '/demo/applications/2',
    '/demo/settings/search',
    '/demo/settings/delivery',
    '/demo/settings/appearance',
    '/demo/settings/model',
    '/demo/settings/matching',
    '/demo/settings/connection',
    '/demo/settings/profile',
  ])('should show %s without English text', async (path) => {
    renderNorwegianRoutes(routes, path)

    await screen.findByRole('heading', { level: 1 })

    expectNoEnglish(MACHINE_TEXTS)
  })
})
