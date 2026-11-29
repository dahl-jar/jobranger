import { describe, expect, it } from 'vitest'
import { groupFor } from './routes.ts'
import { RELAY } from './test/fakeEnv.ts'

describe('groupFor', () => {
  it.each([
    ['/pair/nonce', 'pair'],
    ['/pair', 'pair'],
    ['/session/web', 'session'],
    ['/hub', 'hub'],
    ['/hub?access_token=abc', 'hub'],
    ['/healthz', undefined],
    ['/pairing', undefined],
    ['//pair/nonce', undefined],
  ])('should put %s in the %s group', (path, group) => {
    expect(groupFor(`${RELAY}${path}`)).toBe(group)
  })
})
