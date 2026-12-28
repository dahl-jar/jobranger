import type { AdsSnapshot } from '@/contract/payload.gen'
import { parsePayload } from '@/contract/parseMessage'

const golden = import.meta.glob<unknown>('@messages/fixtures/payload/ads.snapshot.json', { eager: true, import: 'default' })

function loadAdsSnapshot(): AdsSnapshot {
  const entry = Object.values(golden)[0]
  if (entry === undefined) throw new Error('golden payload ads.snapshot.json not found under messages/fixtures/payload')
  const payload = parsePayload(JSON.stringify(entry))
  if (payload.type !== 'ads.snapshot') {
    throw new Error(`ads.snapshot.json holds a ${payload.type} payload`)
  }
  return payload
}

const REALISTIC_IDS = ['finn:401234567', 'teamtailor:org/1']

function withRealisticIds(snapshot: AdsSnapshot): AdsSnapshot {
  return {
    ...snapshot,
    active: snapshot.active.map((ad, index) => ({ ...ad, id: REALISTIC_IDS[index] ?? ad.id })),
  }
}

export const ADS_SNAPSHOT = withRealisticIds(loadAdsSnapshot())

function at<T>(items: readonly T[], index: number): T {
  const item = items[index]
  if (item === undefined) {
    throw new Error(`golden payload has no item at index ${index}`)
  }
  return item
}

export const DATED_AD = at(ADS_SNAPSHOT.active, 0)
export const APPLIED_AD = at(ADS_SNAPSHOT.active, 1)
