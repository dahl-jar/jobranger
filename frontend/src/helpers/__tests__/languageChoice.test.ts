import { describe, expect, it, vi } from 'vitest'
import { initialLanguage, saveLanguage } from '@/helpers/languageChoice'
import { blockStorage } from '@/helpers/__tests__/stubBrowserApis'

describe('initialLanguage', () => {
  it('should follow the browser language when storage is blocked', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('nb-NO')
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('The operation is insecure.', 'SecurityError')
    })

    expect(initialLanguage()).toBe('nb')
  })
})

describe('saveLanguage', () => {
  it('should keep the page working when storage is blocked', () => {
    blockStorage('setItem')

    expect(() => saveLanguage('nb')).not.toThrow()
  })
})
