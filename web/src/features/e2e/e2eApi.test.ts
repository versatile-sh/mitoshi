import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { isReading, mediaUrl } from './e2eApi'
import { media } from './testData'

const problem = (code: string, status: number) => ({ status, data: { code, title: 't', status } })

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

  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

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
