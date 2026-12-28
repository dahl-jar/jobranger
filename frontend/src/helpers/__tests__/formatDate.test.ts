import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import { pinTimeZone, TEST_TIME_ZONE } from '@/helpers/__tests__/testClock'
import { formatDue } from '@/helpers/formatDate'

const TODAY = '2026-10-08'
const NEW_YORK = 'America/New_York'

pinTimeZone()

describe('formatDue', () => {
  it.each([
    { deadline: '2026-10-10', today: TODAY, due: '10 Oct', note: 'in 2 days' },
    { deadline: '2026-10-09', today: TODAY, due: '9 Oct', note: 'tomorrow' },
    { deadline: '2026-10-08', today: TODAY, due: '8 Oct', note: 'today' },
    { deadline: '2026-10-07', today: TODAY, due: '7 Oct', note: 'passed' },
    { deadline: '2026-03-30', today: '2026-03-28', due: '30 Mar', note: 'in 2 days' },
    { deadline: '2028-02-29', today: '2028-02-27', due: '29 Feb', note: 'in 2 days' },
  ])('should show $due and $note for deadline $deadline', ({ deadline, today, due, note }) => {
    expect(formatDue(deadline, today)).toEqual({ due, note })
  })

  describe('west of UTC', () => {
    beforeAll(() => {
      vi.stubEnv('TZ', NEW_YORK)
    })

    afterAll(() => {
      vi.stubEnv('TZ', TEST_TIME_ZONE)
    })

    it('should read a plain day as a local day', () => {
      expect(formatDue('2026-10-10', TODAY)).toEqual({ due: '10 Oct', note: 'in 2 days' })
    })
  })
})
