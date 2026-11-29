import { describe, expect, it } from 'vitest'
import { payloadFixtures } from '@/contract/fixtures.gen'
import type { ConfigPatch, ConfigSnapshot } from '@/contract/payload.gen'
import { applyConfigPatch } from '@/helpers/applyConfigPatch'

const CONFIG = payloadFixtures['config.snapshot']

describe('applyConfigPatch', () => {
  it.each<{ section: string; patch: ConfigPatch; expected: object }>([
    { section: 'targets', patch: { targets: { places: [] } }, expected: { targets: { ...CONFIG.targets, places: [] } } },
    { section: 'sources', patch: { sources: { finn: true } }, expected: { sources: { ...CONFIG.sources, finn: true } } },
    { section: 'schedule', patch: { schedule: { times: ['06:00'] } }, expected: { schedule: { ...CONFIG.schedule, times: ['06:00'] } } },
    { section: 'notify', patch: { notify: { website: false } }, expected: { notify: { ...CONFIG.notify, website: false } } },
    {
      section: 'model',
      patch: { model: { monthly_limit_usd: null } },
      expected: { model: { ...CONFIG.model, monthly_limit_usd: null } },
    },
    { section: 'language', patch: { language: 'nb' }, expected: { language: 'nb' } },
  ])('should change only the patched field in $section', ({ patch, expected }) => {
    expect(applyConfigPatch(CONFIG, patch)).toEqual({ ...CONFIG, ...expected })
  })

  it.each<{ name: string; patch: ConfigPatch; read: (config: ConfigSnapshot) => unknown; expected: unknown }>([
    {
      name: 'email address',
      patch: { notify: { email: { on: false } } },
      read: (config) => config.notify.email,
      expected: { on: false, address: CONFIG.notify.email.address },
    },
    {
      name: 'output price',
      patch: { model: { price: { input_per_mtok: 1 } } },
      read: (config) => config.model.price,
      expected: { input_per_mtok: 1, output_per_mtok: CONFIG.model.price.output_per_mtok },
    },
  ])('should keep the $name when a sibling field changes', ({ patch, read, expected }) => {
    expect(read(applyConfigPatch(CONFIG, patch))).toEqual(expected)
  })
})
