import { act, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { foundApplication, handApplication } from '@/components/ApplicationsScreen/__tests__/sampleApplications'
import { UNDO_WINDOW_MS, useRemoveWithUndo } from '@/components/ApplicationsScreen/useRemoveWithUndo'

function setVisibility(state: DocumentVisibilityState) {
  Object.defineProperty(document, 'visibilityState', { configurable: true, value: state })
  document.dispatchEvent(new Event('visibilitychange'))
}

function renderRemoval() {
  const onRemove = vi.fn()
  const view = renderHook(() => useRemoveWithUndo(onRemove))
  act(() => {
    view.result.current.remove(foundApplication)
  })
  return { ...view, onRemove }
}

describe('useRemoveWithUndo', () => {
  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    setVisibility('visible')
  })

  it('should not send the removal after Undo', () => {
    const { result, onRemove } = renderRemoval()
    act(() => {
      vi.advanceTimersByTime(UNDO_WINDOW_MS / 2)
      result.current.undo()
    })
    expect(result.current.pending).toBeUndefined()
    act(() => {
      result.current.remove(handApplication)
    })

    act(() => {
      vi.advanceTimersByTime(UNDO_WINDOW_MS / 2)
    })

    expect(onRemove).not.toHaveBeenCalled()
    expect(result.current.pending).toBe(handApplication)
  })

  it.each([
    { state: 'hidden', leave: () => act(() => setVisibility('hidden')) },
    { state: 'left', leave: (unmount: () => void) => unmount() },
  ])('should send the removal at once when the page is $state', ({ leave }) => {
    const { unmount, onRemove } = renderRemoval()

    leave(unmount)

    expect(onRemove).toHaveBeenCalledExactlyOnceWith(foundApplication.id)
  })

  it('should send the earlier removal when a second one starts', () => {
    const { result, onRemove } = renderRemoval()

    act(() => {
      result.current.remove(handApplication)
    })
    act(() => {
      vi.advanceTimersByTime(UNDO_WINDOW_MS)
    })

    expect(onRemove.mock.calls).toEqual([[foundApplication.id], [handApplication.id]])
  })
})
