import { describe, expect, it } from 'vitest'
import { ENVELOPE_INVALID_COUNT, PAYLOAD_INVALID_COUNT } from '@/contract/__tests__/fixtureCounts'
import { envelopeFixtures, payloadFixtures } from '../fixtures.gen'
import { CIPHERTEXT_B64_MAX_CHARS, GCM_TAG_BYTES, HELLO_MAX_BYTES, MAX_INTEGER_DIGITS, MAX_JSON_DEPTH } from '../messageLimits'
import { ContractError, parseEnvelope, parsePayload } from '../parseMessage'

const invalidPayloads = Object.entries(
  import.meta.glob<string>('@messages/fixtures/payload-invalid/*.json', {
    eager: true,
    query: '?raw',
    import: 'default',
  }),
)
const invalidEnvelopes = Object.entries(
  import.meta.glob<string>('@messages/fixtures/envelope-invalid/*.json', {
    eager: true,
    query: '?raw',
    import: 'default',
  }),
)
const OVERSIZE_TIMEOUT_MS = 30_000
const OVERSIZE_EMAIL = `a@${'b.'.repeat(4_000_000)}cc`
const MAX_SEQ = 2 ** 32 - 1
const HELLO_MIN_CIPHERTEXT = 'AAAA'
const base64UrlChars = (bytes: number) => Math.ceil((bytes * 4) / 3)
const adMarkText = JSON.stringify(payloadFixtures['ad.mark'])
const nested = (depth: number) => `${'['.repeat(depth)}${']'.repeat(depth)}`
const withExtra = (extra: string) => adMarkText.replace('"v":1,', `"v":1,"extra":${extra},`)
const payloadText = (name: keyof typeof payloadFixtures, from: string, to: string) =>
  JSON.stringify(payloadFixtures[name]).replace(from, to)
const intRejection = (pointer: string) => `${pointer} must be integer`
const rejection = (errors: string[], messageType?: string) =>
  expect.objectContaining({ name: 'ContractError', errors, messageType })

describe('parsePayload', () => {
  it.each(Object.entries(payloadFixtures))('should accept payload fixture %s', (_, fixture) => {
    expect(parsePayload(JSON.stringify(fixture))).toEqual(fixture)
  })

  it('should find every invalid fixture', () => {
    expect([invalidPayloads.length, invalidEnvelopes.length]).toEqual([PAYLOAD_INVALID_COUNT, ENVELOPE_INVALID_COUNT])
  })

  it.each(invalidPayloads)('should reject invalid payload %s', (_, raw) => {
    expect(() => parsePayload(raw)).toThrow(ContractError)
  })

  it.each([
    { name: 'an unknown field', raw: { ...payloadFixtures['ad.mark'], extra: 1 } },
    {
      name: 'an unknown hidden count key',
      raw: { ...payloadFixtures['ads.snapshot'], hidden_counts: { ...payloadFixtures['ads.snapshot'].hidden_counts, unknown: 'a' } },
    },
  ])('should return $name unchanged', ({ raw }) => {
    expect(parsePayload(JSON.stringify(raw))).toEqual(raw)
  })

  it('should reject an oversize email address before its pattern runs', () => {
    const snapshot = payloadFixtures['config.snapshot']
    const raw = {
      ...snapshot,
      notify: { ...snapshot.notify, email: { on: true, address: OVERSIZE_EMAIL } },
    }

    expect(() => parsePayload(JSON.stringify(raw))).toThrow(ContractError)
  }, OVERSIZE_TIMEOUT_MS)

  it.each([
    ['duplicate key', adMarkText.replace('"v":1,', '"v":1,"mark":"applied",'), 'duplicate object key'],
    ['duplicate escaped key', adMarkText.replace('"v":1,', '"v":1,"\\u006dark":"applied",'), 'duplicate object key'],
    ['duplicate first key', withExtra('{"a":1,"a":2}'), 'duplicate object key'],
    ['invalid key escape', withExtra('{"\\x":1}'), 'object key is not a JSON string'],
    ['unterminated string', '{"a":"abc', 'unterminated string'],
    ['nesting over max depth', withExtra(nested(MAX_JSON_DEPTH)), `nesting deeper than ${MAX_JSON_DEPTH}`],
    [
      'integer over max digits',
      withExtra('1'.repeat(MAX_INTEGER_DIGITS + 1)),
      `integer longer than ${MAX_INTEGER_DIGITS} digits`,
    ],
    ['lone surrogate', withExtra('"\\ud800"'), 'string holds a lone surrogate', 'ad.mark'],
    ['lone surrogate in array', withExtra('["\\ud800"]'), 'string holds a lone surrogate', 'ad.mark'],
    ['lone surrogate key', withExtra('{"\\ud800":1}'), 'key holds a lone surrogate', 'ad.mark'],
    ['infinite number', withExtra('1e400'), 'non-finite number', 'ad.mark'],
    ['an integer written with an exponent', payloadText('application.update', '"application_id":2', '"application_id":2e0'), intRejection('/application_id'), 'application.update'],
    ['an integer written with a fraction in a constant', payloadText('ad.mark', '"v":1', '"v":1.0'), intRejection('/v'), 'ad.mark'],
    ['an integer written with a fraction in a nullable field', payloadText('run.progress', '"found_new":12', '"found_new":12.0'), intRejection('/sources/0/found_new'), 'run.progress'],
    ['an integer written with a fraction in a later array item', payloadText('usage.snapshot', '"calls":41', '"calls":41.0'), intRejection('/days/1/calls'), 'usage.snapshot'],
    ['an integer written with a fraction under an escaped key', payloadText('application.update', '"application_id":2', '"\\u0061pplication_id":2.0'), intRejection('/application_id'), 'application.update'],
  ])('should reject %s', (_, text, problem, messageType?: string) => {
    expect(() => parsePayload(text)).toThrow(rejection([problem], messageType))
  })

  it.each([
    ['a whole float where the schema wants a number', payloadText('usage.snapshot', '"month_usd":2.35', '"month_usd":2.0'), { month_usd: 2 }],
    ['a fraction in an unknown field', withExtra('1.0'), { extra: 1 }],
    ['a fraction in a field another message type keeps as integer', payloadText('ad.mark', '"v":1,', '"v":1,"application_id":2.0,'), { application_id: 2 }],
    ['nesting at max depth', withExtra(nested(MAX_JSON_DEPTH - 1)), payloadFixtures['ad.mark']],
    ['integer at max digits', withExtra(`-${'9'.repeat(MAX_INTEGER_DIGITS)}`), payloadFixtures['ad.mark']],
    ['fraction with long mantissa', withExtra(`0.${'1'.repeat(MAX_INTEGER_DIGITS + 1)}`), payloadFixtures['ad.mark']],
    ['brackets inside a string', withExtra(`"${nested(MAX_JSON_DEPTH)}"`), payloadFixtures['ad.mark']],
    ['brackets after an escaped quote', withExtra(`"\\"${nested(MAX_JSON_DEPTH)}"`), payloadFixtures['ad.mark']],
    ['sibling arrays past max depth', withExtra(`[${'[],'.repeat(MAX_JSON_DEPTH)}[]]`), payloadFixtures['ad.mark']],
    ['sibling objects past max depth', withExtra(`[${'{},'.repeat(MAX_JSON_DEPTH)}{}]`), payloadFixtures['ad.mark']],
    ['repeated strings in an array', withExtra('["a","b","b"]'), payloadFixtures['ad.mark']],
    ['surrogate pair', withExtra('"\\ud83d\\ude00"'), payloadFixtures['ad.mark']],
  ])('should accept %s', (_, text, fields) => {
    expect(parsePayload(text)).toMatchObject(fields)
  })
})

describe('parseEnvelope', () => {
  it.each([
    ...Object.entries(envelopeFixtures),
    ['first seq', { ...envelopeFixtures.data, seq: 1 }],
    ['last seq', { ...envelopeFixtures.data, seq: MAX_SEQ }],
    ['shortest hello step', { ...envelopeFixtures.hello, ciphertext: HELLO_MIN_CIPHERTEXT }],
    ['shortest data ciphertext', { ...envelopeFixtures.data, ciphertext: 'A'.repeat(base64UrlChars(GCM_TAG_BYTES)) }],
    ['longest data ciphertext', { ...envelopeFixtures.data, ciphertext: 'A'.repeat(CIPHERTEXT_B64_MAX_CHARS) }],
    ['longest hello step', { ...envelopeFixtures.hello, ciphertext: 'A'.repeat(base64UrlChars(HELLO_MAX_BYTES)) }],
  ])('should accept envelope fixture %s', (_, envelope) => {
    expect(parseEnvelope(JSON.stringify(envelope))).toEqual(envelope)
  })

  it.each(invalidEnvelopes)('should reject invalid envelope %s', (_, raw) => {
    expect(() => parseEnvelope(raw)).toThrow(ContractError)
  })
})
