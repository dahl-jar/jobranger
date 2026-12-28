import { afterEach, describe, expect, it, vi } from 'vitest'
import { decodeBase64Url, encodeBase64Url } from '@/helpers/base64url'
import { answerOffer, beginHandshake, createHandshakeSecrets, FrameError, finishHandshake, HandshakeError, pairTag, type Session } from '@/services/relaySession/encryptedSession'
import { FakeCli } from '@/services/relaySession/__tests__/fakeCli'
import { SESSION_VECTOR as VECTOR, vectorStart } from '@/services/relaySession/__tests__/sessionVector'

const OFFER = { t: 'offer', cliStatic: decodeBase64Url(VECTOR.cli_static_public), cliEph: decodeBase64Url(VECTOR.cli_eph_public) } as const

afterEach(() => {
  vi.restoreAllMocks()
})

async function liveSession(): Promise<{ cli: FakeCli; session: Session }> {
  const cli = await FakeCli.create()
  const webStatic = await crypto.subtle.generateKey({ name: 'X25519' }, false, ['deriveBits'])
  const { commit, pending } = await beginHandshake({ webStatic, agent: 'Firefox on macOS' })
  const offer = await cli.offer(commit)
  const { reveal, offered } = await answerOffer(pending, { t: 'offer', ...offer }, undefined)
  const mac = await cli.reveal(reveal, decodeBase64Url(pending.sid))
  const { session } = await finishHandshake(offered, { t: 'confirm', mac })
  return { cli, session }
}

describe('session vector', () => {
  it('should answer the vector CLI confirm with the vector browser confirm and words', async () => {
    const { commit, pending } = await vectorStart()
    const { reveal, offered } = await answerOffer(pending, OFFER, undefined)

    const { confirm, words, session } = await finishHandshake(offered, { t: 'confirm', mac: decodeBase64Url(VECTOR.confirm_cli) })

    const plaintext = await session.open(VECTOR.frame_seq, VECTOR.frame_ciphertext)
    expect([
      encodeBase64Url(commit.browserStatic),
      encodeBase64Url(commit.commit),
      pending.sid,
      encodeBase64Url(reveal.browserEph),
      encodeBase64Url(reveal.nonceB),
      reveal.agent,
      encodeBase64Url(confirm.mac),
      words,
      new TextDecoder().decode(plaintext),
      encodeBase64Url(await pairTag(VECTOR.pair_code, VECTOR.channel)),
    ]).toEqual([
      VECTOR.browser_static_public,
      VECTOR.commit,
      VECTOR.sid,
      VECTOR.browser_eph_public,
      VECTOR.nonce_b,
      VECTOR.agent,
      VECTOR.confirm_browser,
      VECTOR.words,
      VECTOR.frame_plaintext,
      VECTOR.pair_tag,
    ])
  })
})

describe('beginHandshake', () => {
  it('should make the ephemeral private key non-extractable', async () => {
    const { ephemeral } = await createHandshakeSecrets()

    expect(ephemeral.privateKey.extractable).toBe(false)
  })
})

describe('answerOffer', () => {
  it('should make the session encryption and MAC keys non-extractable', async () => {
    const { pending } = await vectorStart()

    const { offered } = await answerOffer(pending, OFFER, undefined)

    expect([offered.sendKey, offered.receiveKey, offered.confirmKey].map((key) => key.extractable)).toEqual([false, false, false])
  })
})

describe('answerOffer zero secret', () => {
  it('should throw HandshakeError zero when an engine returns an all-zero secret', async () => {
    const { pending } = await vectorStart()
    vi.spyOn(crypto.subtle, 'deriveBits').mockResolvedValue(new ArrayBuffer(32))

    await expect(answerOffer(pending, OFFER, undefined)).rejects.toThrow(new HandshakeError('zero'))
  })
})

describe('Session', () => {
  it.each([
    { rule: 'a replayed seq', next: 1 },
    { rule: 'a skipped seq', next: 3 },
  ])('should throw FrameError seq for $rule', async ({ next }) => {
    const { cli, session } = await liveSession()
    const first = await cli.seal('one')
    await session.open(first.seq, first.ciphertext)
    const second = await cli.seal('two', next)

    await expect(session.open(second.seq, second.ciphertext)).rejects.toThrow(new FrameError('seq'))
  })
})
