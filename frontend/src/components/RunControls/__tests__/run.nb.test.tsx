import { screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { RunProgress as RunProgressMessage } from '@/contract/payload.gen'
import { RunFinishedBanner } from '@/components/RunControls/RunFinishedBanner'
import { RunProgress } from '@/components/RunControls/RunProgress'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegian } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const progress = payloadFixtures['run.progress']
describe('run in bokmål', () => {
  it('should show the progress of every step state without English text', async () => {
    const run: RunProgressMessage = {
      ...progress,
      sources: [
        { source: 'nav', state: 'done', found_new: 3 },
        { source: 'teamtailor', state: 'active', found_new: null },
        { source: 'finn', state: 'failed', found_new: null },
        { source: 'ashby', state: 'pending', found_new: null },
      ],
      model: { state: 'skipped', checked: 0, total: 0, results_by: null },
    }
    renderNorwegian(<RunProgress progress={run} editsDisabled={false} onCancel={vi.fn()} />)

    expect(await screen.findByRole('progressbar', { name: 'Fremdrift for kjøringen' })).toBeInTheDocument()
    expectNoEnglish()
  })

  it('should sum up two unread sources without English text', async () => {
    const view = {
      kind: 'finished' as const,
      result: { ...payloadFixtures['run.finished'], failed_sources: ['finn' as const, 'linkedin' as const] },
    }
    renderNorwegian(<RunFinishedBanner view={view} onDismiss={vi.fn()} />)

    expect(await screen.findByText('Kunne ikke lese FINN og LinkedIn.')).toBeInTheDocument()
    expectNoEnglish()
  })
})
