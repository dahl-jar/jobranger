import { screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { AdDetail } from '@/components/AdDetailPage/AdDetail'
import { ADS_SNAPSHOT, APPLIED_AD, CONFIG_SNAPSHOT, DATED_AD, YEARS_HIDDEN_AD } from '@/contract/__tests__/goldenPayloads'
import { JobsView } from '@/components/JobsView/JobsView'
import { ListTabs } from '@/components/JobTabs/ListTabs'
import { type JobList, listCounts } from '@/helpers/adSelectors'
import { expectNoEnglish } from '@/displayText/__tests__/findEnglishText'
import { renderNorwegian } from '@/components/LanguageProvider/__tests__/pageWithLanguage'

const MARK_ERROR = 'offline'
const APPLICATIONS_TOTAL = 3
const AD_DATA = [
  ...ADS_SNAPSHOT.active.flatMap((ad) => [ad.title, ad.company, ad.place, ad.summary, ad.reason, ...ad.gaps, ...ad.checks.map((check) => check.text)]),
  ...ADS_SNAPSHOT.hidden.flatMap((ad) => [ad.title, ad.company, ad.reason]),
  ...ADS_SNAPSHOT.closed.flatMap((ad) => [ad.title, ad.company]),
  ...CONFIG_SNAPSHOT.roles.map((role) => role.label),
]

function renderList(list: JobList) {
  renderNorwegian(
    <>
      <ListTabs counts={listCounts(ADS_SNAPSHOT)} applications={APPLICATIONS_TOTAL} />
      <JobsView
        list={list}
        snapshot={ADS_SNAPSHOT}
        config={CONFIG_SNAPSHOT}
        reason={undefined}
        movedIds={new Set([YEARS_HIDDEN_AD.id])}
        errors={{ [DATED_AD.id]: MARK_ERROR }}
        disabled={false}
        onMark={vi.fn()}
        onUnmark={vi.fn()}
        onShowAnyway={vi.fn()}
        onReasonChange={vi.fn()}
      />
    </>,
  )
}

function renderDetail() {
  renderNorwegian(
    <AdDetail ad={{ ...APPLIED_AD, summary: 'Bygg API-er.' }} today={ADS_SNAPSHOT.as_of} roles={CONFIG_SNAPSHOT.roles} from="today" disabled={false} error={MARK_ERROR} onMark={vi.fn()} onUnmark={vi.fn()} />,
  )
}

describe('jobs in bokmål', () => {
  it.each(['today', 'active', 'hidden', 'closed', 'all'] as const)('should show the %s list without English text', async (list) => {
    renderList(list)

    expect(await screen.findByRole('navigation', { name: 'Lister' })).toBeInTheDocument()
    expectNoEnglish(AD_DATA)
  })

  it('should show an applied ad in detail without English text', async () => {
    renderDetail()

    expect(await screen.findByRole('link', { name: 'Tilbake til «I dag»' })).toBeInTheDocument()
    expectNoEnglish(AD_DATA)
  })
})
