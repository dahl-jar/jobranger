import { describe, expect, it, vi } from 'vitest'
import { readStoredTheme } from '@/helpers/applyTheme'

describe('readStoredTheme', () => {
  it('should default to dark when storage is blocked', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new DOMException('blocked', 'SecurityError')
    })

    expect(readStoredTheme()).toBe('dark')
  })
})
