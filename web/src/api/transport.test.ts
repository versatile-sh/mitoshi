import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigUnavailableError, detectMode } from './transport'

const stubLocation = (search: string): void => {
  vi.stubGlobal('location', { search })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('detectMode', () => {
  it('serves sample data only when demo is explicit', async () => {
    stubLocation('?demo')
    const fetchSpy = vi.fn()
    vi.stubGlobal('fetch', fetchSpy)
    expect((await detectMode()).mode).toBe('demo')
    expect(fetchSpy).not.toHaveBeenCalled()
  })

  it('reads the server config', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => Response.json({ mode: 'server', repos: ['o/r'] }))
    expect(await detectMode()).toEqual({ mode: 'server', repos: ['o/r'] })
  })

  it('throws instead of falling back to demo when the server is down', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => {
      throw new TypeError('network')
    })
    await expect(detectMode()).rejects.toBeInstanceOf(ConfigUnavailableError)
  })

  it('throws on a 502', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => new Response('bad gateway', { status: 502 }))
    await expect(detectMode()).rejects.toMatchObject({ status: 502 })
  })

  it('throws on a body that is not a config', async () => {
    stubLocation('')
    vi.stubGlobal('fetch', async () => Response.json({ hello: 'world' }))
    await expect(detectMode()).rejects.toBeInstanceOf(ConfigUnavailableError)
  })
})
