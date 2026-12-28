import 'fake-indexeddb/auto'
import { createStore, get } from 'idb-keyval'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { clearPairing, clearPairingOf, generateWebKeys, loadPairing, savePairing, StorageError, type StoredPairing } from '@/services/pairingStore/pairingStorage'
import { TEST_CHANNEL, storedPairing } from '@/services/pairingStore/__tests__/storedPairing'

const engine = vi.hoisted(() => ({ dropKeys: false }))

vi.mock('idb-keyval', async (importOriginal) => {
  const actual = await importOriginal<typeof import('idb-keyval')>()
  return {
    ...actual,
    set: async (key: IDBValidKey, value: unknown, store?: Parameters<typeof actual.set>[2]) => {
      const dropped = engine.dropKeys && typeof value === 'object' && value !== null ? { ...value, webStatic: null } : value
      return actual.set(key, dropped, store)
    },
  }
})

async function pairing(overrides: Partial<StoredPairing> = {}): Promise<StoredPairing> {
  const unconfirmed = await storedPairing({ pending: true })
  delete unconfirmed.cliStaticPublicKey
  return { ...unconfirmed, ...overrides }
}

afterEach(async () => {
  engine.dropKeys = false
  vi.unstubAllGlobals()
  await clearPairing()
})

describe('pairingStorage', () => {
  it('should generate the web private key as non-extractable', async () => {
    const keys = await generateWebKeys()

    expect([keys.privateKey.extractable, keys.privateKey.usages]).toEqual([false, ['deriveBits']])
  })

  it('should throw StorageError when the keys do not read back', async () => {
    engine.dropKeys = true

    await expect(savePairing(await pairing())).rejects.toThrow(StorageError)
  })

  it.each([
    { when: 'it is granted', persist: async () => true, asked: 1 },
    { when: 'the prompt stays open', persist: () => new Promise<boolean>(() => undefined), asked: 1 },
    {
      when: 'the request throws',
      persist: () => {
        throw new DOMException('denied', 'SecurityError')
      },
      asked: 1,
    },
    { when: 'the browser has no storage manager', persist: undefined, asked: 0 },
  ])('should ask for persistent storage after saving and keep the pairing when $when', async ({ persist, asked }) => {
    const request = vi.fn(persist ?? (async () => true))
    vi.stubGlobal('navigator', persist ? { storage: { persist: request } } : {})

    await savePairing(await pairing())

    vi.unstubAllGlobals()
    expect([request.mock.calls.length, (await loadPairing())?.ticket]).toEqual([asked, 'ticket-one'])
  })

  it.each([
    { name: 'a missing web key', value: async () => ({ ...(await pairing()), webStatic: undefined }) },
    { name: 'a web key pair of plain objects', value: async () => ({ ...(await pairing()), webStatic: { privateKey: {}, publicKey: {} } }) },
    { name: 'a missing paired time', value: async () => ({ ...(await pairing()), pairedAt: undefined }) },
  ])('should load nothing for a stored value with $name', async ({ value }) => {
    const { set, createStore } = await import('idb-keyval')
    await set('current', await value(), createStore('jobranger', 'pairing'))

    expect(await loadPairing()).toBeUndefined()
  })

  it('should keep the pairing under the current key of the jobranger pairing store', async () => {
    const saved = await pairing()

    await savePairing(saved)

    expect(await get<StoredPairing>('current', createStore('jobranger', 'pairing'))).toMatchObject({ channel: saved.channel })
  })
})

describe('clearPairingOf', () => {
  it('should keep a pairing of another channel', async () => {
    await savePairing(await pairing())
    await clearPairingOf(TEST_CHANNEL)
    expect(await loadPairing()).toBeUndefined()
    await savePairing(await pairing({ channel: 'channel-two' }))

    await clearPairingOf(TEST_CHANNEL)

    expect((await loadPairing())?.channel).toBe('channel-two')
  })
})
