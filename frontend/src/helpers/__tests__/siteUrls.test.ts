import { describe, expect, it } from 'vitest'
import { urlOverride } from '@/helpers/siteUrls'

const COMMITTED = 'https://relay.example.test'

describe('urlOverride', () => {
  it.each(['ftp://relay.example.test', 'relay.example.test', 'javascript:alert(1)'])(
    'should throw when the override %s is not an http url',
    (override) => {
      expect(() => urlOverride(override, COMMITTED)).toThrow('is not an http(s) URL')
    },
  )
})
