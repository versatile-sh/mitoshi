import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import shopFleetFile from '../../../public/demo/fleet/web-shop/e2e.json'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { inDemo, isGone, isReading, mediaUrl, PAGE_ROWS } from './e2eApi'
import { media } from './testData'

const problem = (code: string, status: number) => ({ status, data: { code, title: 't', status } })

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

describe('isGone', () => {
  it('knows a missing thing from the server and from a plain file host', () => {
    expect(isGone(problem('not_found', 404))).toBe(true)
    expect(isGone({ status: 'PARSING_ERROR', originalStatus: 404, data: 'not found' })).toBe(true)
    expect(isGone(problem('unavailable', 503))).toBe(false)
  })
})

describe('inDemo', () => {
  const page = {
    queryArg: { repo: 'versatile-sh/web-shop', org: '', since: '14d' },
    pageParam: '50',
  }

  it('narrows a list of the sample by the runs of the same repository, one page at a time', async () => {
    const fetched = vi.fn<(url: string) => Promise<Response>>(() =>
      Promise.resolve(Response.json(shopFleetFile)),
    )
    vi.stubGlobal('location', { search: '?demo' })
    vi.stubGlobal('fetch', fetched)
    setTransport(createTransport('demo'))
    const narrow = vi.fn((answer: string) => `${answer}, narrowed`)
    expect(await inDemo('the list', page, () => narrow)).toBe('the list, narrowed')
    expect(fetched.mock.calls).toEqual([['/demo/fleet/web-shop/e2e.json']])
    expect(narrow.mock.calls).toMatchObject([
      [
        'the list',
        { ...page.queryArg, limit: PAGE_ROWS, cursor: '50' },
        { run_count: shopFleetFile.run_count },
      ],
    ])
  })

  it('leaves the answer of a server as it is', async () => {
    setTransport(createTransport('server'))
    const narrow = vi.fn((answer: string) => answer)
    expect(await inDemo('the list', page, () => narrow)).toBe('the list')
    expect(narrow).not.toHaveBeenCalled()
  })
})

describe('isReading', () => {
  it('is a wait while the server still reads the artifacts of the run', () => {
    expect(isReading({ error: problem('not_ready', 503) })).toBe(true)
  })

  it('is over once there is data, and is not another failure', () => {
    expect(isReading({ currentData: {}, error: problem('not_ready', 503) })).toBe(false)
    expect(isReading({ error: problem('unavailable', 503) })).toBe(false)
    expect(isReading({ error: problem('not_found', 404) })).toBe(false)
    expect(isReading({})).toBe(false)
  })
})

describe('mediaUrl', () => {
  const run = { repo: 'o/r', id: 9, attempt: 1 }

  it('asks the server for the bytes by the id of the item, never by its name', () => {
    setTransport(createTransport('server'))
    const url = mediaUrl(run, media({ id: 'f'.repeat(32), name: '../../etc/passwd' }))
    expect(url).toContain('run/e2e/media?')
    expect(url).toContain(`media=${'f'.repeat(32)}`)
    expect(url).not.toContain('passwd')
  })

  it('shows an invented file of the same kind and role on sample data', () => {
    vi.stubGlobal('location', { search: '?demo' })
    setTransport(createTransport('demo'))
    expect(mediaUrl(run, media({ role: 'expected' }))).toBe('/demo/media/expected.webp')
    expect(mediaUrl(run, media({ kind: 'video' }))).toBe('/demo/media/recording.webm')
    expect(mediaUrl(run, media({ name: 'full-page.png' }))).toBe('/demo/media/full-page.webp')
    expect(mediaUrl(run, media({ kind: 'trace' }))).toBe('/demo/media/trace.zip')
  })

  it('shows the own pictures and the own recording of the sample shop', () => {
    vi.stubGlobal('location', { search: '?demo' })
    setTransport(createTransport('demo'))
    const shop = { ...run, repo: 'versatile-sh/web-shop' }
    const picture = media({ name: 'order-confirmed-expected.png', role: 'expected' })
    expect(mediaUrl(shop, picture)).toBe('/demo/media/shop/order-confirmed-expected.webp')
    expect(mediaUrl(shop, media({ kind: 'video', name: 'card-declined.webm' }))).toBe(
      '/demo/media/shop/card-declined.webm',
    )
  })
})
