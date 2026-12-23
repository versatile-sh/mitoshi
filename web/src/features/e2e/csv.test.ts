import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { csvUrl, saveCsv } from './csv'

const params = { since: '24h', repo: 'o/r', org: '', sort: 'flaky' }

afterEach(() => {
  setTransport(createTransport('demo'))
  vi.unstubAllGlobals()
})

describe('the CSV file of a list', () => {
  it('has the whole list with the filters of the page and no page size', () => {
    setTransport(createTransport('server'))
    const asked = new URL(csvUrl({ path: 'e2e/tests', params }), 'http://x/').searchParams
    expect(Object.fromEntries(asked)).toEqual({ since: '24h', repo: 'o/r', sort: 'flaky', format: 'csv' })
  })

  it('is a file of the sample data on a page without a server', () => {
    vi.stubGlobal('location', { search: '?demo' })
    setTransport(createTransport('demo'))
    expect(csvUrl({ path: 'e2e', params })).toBe('/demo/e2e.csv')
  })

  it('is saved under the name the server gives it, without leaving the page', () => {
    const link = { href: '', download: 'x', click: vi.fn(), remove: vi.fn() }
    const append = vi.fn()
    vi.stubGlobal('location', { search: '?demo' })
    vi.stubGlobal('document', { createElement: () => link, body: { append } })
    saveCsv({ path: 'e2e', params })
    expect(link).toMatchObject({ href: '/demo/e2e.csv', download: '' })
    expect(append).toHaveBeenCalledWith(link)
    expect(link.click).toHaveBeenCalledOnce()
    expect(link.remove).toHaveBeenCalledOnce()
  })
})
