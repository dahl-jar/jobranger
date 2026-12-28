import { describe, expect, it, vi } from 'vitest'
import { parseDeepLink, savePendingDeepLink, takePendingDeepLink } from '@/helpers/adDeepLink'
import { DATED_AD } from '@/contract/__tests__/goldenPayloads'
import { deepLinkPath } from '@/helpers/adPaths'

const AD_PATH = '/app/ad'
const ID_MAX_CHARS = 200
const EMAIL_PATH = deepLinkPath({ adId: DATED_AD.id, action: 'applied' })

describe('parseDeepLink', () => {
  it.each([
    ['an unknown action', AD_PATH, '?id=finn%3A1&action=skipped'],
    ['another path', '/app/ads/finn%3A1', '?id=finn%3A1&action=applied'],
    ['no id', AD_PATH, '?action=applied'],
    ['an empty id', AD_PATH, '?id=&action=applied'],
    ['two ids', AD_PATH, '?id=finn%3A1&id=finn%3A2&action=applied'],
    ['two actions', AD_PATH, '?id=finn%3A1&action=applied&action=not_for_me'],
    ['an id over 200 characters', AD_PATH, `?id=${'a'.repeat(ID_MAX_CHARS + 1)}&action=applied`],
    ['a newline in the id', AD_PATH, '?id=finn%3A1%0A&action=applied'],
    ['a C1 control in the id', AD_PATH, '?id=finn%C2%85&action=applied'],
  ])('should ignore a link with %s', (_, pathname, search) => {
    expect(parseDeepLink(pathname, search)).toBeUndefined()
  })
})

describe('savePendingDeepLink', () => {
  it('should skip saving when storage is blocked', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError')
    })

    expect(() => savePendingDeepLink(EMAIL_PATH)).not.toThrow()
  })
})

describe('takePendingDeepLink', () => {
  it.each([
    '//jobs.example.test/app/ad?id=finn%3A1&action=applied',
    '/app/ad?id=finn#top&action=applied',
    '/app/settings/search',
    '/app/ad?id=finn%3A1&action=skipped',
  ])('should drop a saved path that is not an email link: %s', (path) => {
    savePendingDeepLink(path)

    expect(takePendingDeepLink()).toBeUndefined()
  })

  it('should return nothing when storage is blocked', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError')
    })

    expect(takePendingDeepLink()).toBeUndefined()
  })
})
