import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigUnavailableError, createTransport, detectMode } from './transport'

const stubLocation = (search: string): void => {
  vi.stubGlobal('location', { search })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('the demo transport', () => {
  it('serves the files, context and workflow of the demo pull requests and run', () => {
    stubLocation('?demo')
    const t = createTransport('demo')
    expect(t.url({ path: 'pr/files', params: { repo: 'o/r', number: 709 } })).toBe('demo/pr/files-709.json')
    expect(t.url({ path: 'pr/context', params: { repo: 'o/r', number: 709 } })).toBe(
      'demo/pr/context-709.json',
    )
    expect(t.url({ path: 'run/workflow', params: { repo: 'o/r', id: 1 } })).toBe('demo/run/workflow.json')
    expect(t.url({ path: 'repo/workflows', params: { repo: 'o/r' } })).toBe('demo/repo/workflows.json')
  })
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
