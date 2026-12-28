import { describe, expect, it } from 'vitest'
import { ADS_SNAPSHOT, APPLIED_AD, DATED_AD } from '@/contract/__tests__/goldenPayloads'
import { selectActive } from '@/helpers/adSelectors'

const ids = (ads: readonly { id: string }[]) => ads.map((ad) => ad.id)

describe('selectActive', () => {
  const early = { ...DATED_AD, id: 'early', deadline: '2026-10-14' }

  it.each([
    [[APPLIED_AD, DATED_AD, early]],
    [[early, APPLIED_AD, DATED_AD]],
    [[DATED_AD, early, APPLIED_AD]],
    [[early, DATED_AD, APPLIED_AD]],
  ])('should sort by deadline with undated ads last %#', (active) => {
    expect(ids(selectActive({ ...ADS_SNAPSHOT, active }))).toEqual(['early', DATED_AD.id, APPLIED_AD.id])
  })
})
