import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { setTransport } from '../../api/api'
import { createTransport } from '../../api/transport'
import { CsvButton } from './csv'

const params = { since: '24h', repo: 'o/r', org: '', sort: 'flaky' }

describe('CsvButton', () => {
  afterEach(() => {
    setTransport(createTransport('demo'))
    vi.unstubAllGlobals()
  })

  it('asks the server for the whole list with the filters of the page and no page size', () => {
    setTransport(createTransport('server'))
    const out = renderToStaticMarkup(<CsvButton path="e2e/tests" params={params} name="the flaky tests" />)
    const href = /href="([^"]+)"/.exec(out)?.[1]?.replaceAll('&amp;', '&') ?? ''
    expect(Object.fromEntries(new URL(href, 'http://x/').searchParams)).toEqual({
      since: '24h',
      repo: 'o/r',
      sort: 'flaky',
      format: 'csv',
    })
    expect(out).toContain('aria-label="Save the flaky tests as CSV"')
    expect(out).toContain('download')
  })

  it('saves a file of the sample data', () => {
    vi.stubGlobal('location', { search: '?demo' })
    setTransport(createTransport('demo'))
    expect(renderToStaticMarkup(<CsvButton path="e2e" params={params} name="the runs" />)).toContain(
      'href="/demo/e2e.csv"',
    )
  })
})
