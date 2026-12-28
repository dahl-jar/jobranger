import { describe, expect, it } from 'vitest'
import { en } from '@/displayText/en'

interface PayloadSchema {
  $defs: { Fit: { enum: string[] } }
}

const [payloadSchema] = Object.values(
  import.meta.glob<PayloadSchema>('@messages/payload.schema.json', { eager: true, import: 'default' }),
)

describe('message tables', () => {
  it('should label exactly the contract fits', () => {
    expect(Object.keys(en.ui.fit).toSorted()).toEqual(payloadSchema?.$defs.Fit.enum.toSorted())
  })
})
