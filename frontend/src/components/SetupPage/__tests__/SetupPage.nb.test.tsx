import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { SetupPage } from '@/components/SetupPage/SetupPage'
import { setupSteps } from '@/components/SetupPage/setupSteps'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegianRoutes } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const SITE_PAIR_URL = 'https://site-host.example/pair'
const STEP_COUNT = setupSteps(SITE_PAIR_URL).length

function renderStep(step: number) {
  return renderNorwegianRoutes([{ path: '/setup', Component: SetupPage }], `/setup?step=${step}`)
}

describe('SetupPage in bokmål', () => {
  it('should show step 6 without English text', async () => {
    const step = 6
    renderStep(step)

    expect(await screen.findByText(`Steg ${step} av ${STEP_COUNT}`)).toBeInTheDocument()
    expectNoEnglish()
  })
})
