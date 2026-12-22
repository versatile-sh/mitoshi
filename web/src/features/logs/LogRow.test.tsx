import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Facets } from './Facets'
import { LogRow } from './LogRow'
import type { LogLine } from './types'

const line: LogLine = {
  t: '2026-12-18T10:00:00Z',
  repo: 'o/r',
  workflow: 'ci',
  run_id: 7,
  attempt: 1,
  job: 'test-shard-2',
  job_id: 9,
  step: 'Run tests',
  level: 'error',
  text: 'FAIL internal/store\nexit status 1',
}

describe('LogRow', () => {
  const closed = renderToStaticMarkup(<LogRow line={line} open={false} onToggle={() => {}} />)
  const open = renderToStaticMarkup(<LogRow line={line} open onToggle={() => {}} />)

  it('keeps the message on one line that ends in an ellipsis', () => {
    expect(closed).toContain('lg-first truncate')
    expect(closed).not.toContain('clamp-2')
  })

  it('keeps the count of hidden lines outside the ellipsis so it always shows', () => {
    expect(closed).toContain('<span class="lg-more muted">(+1 lines)</span>')
    expect(closed).not.toMatch(/class="lg-first truncate">[^<]*<span/)
  })

  it('never uses the native title; the kit tooltip carries the first line and the crumb', () => {
    expect(closed).not.toContain(' title="')
    expect(closed).toContain('aria-describedby=')
    expect(closed).toContain('test-shard-2 / Run tests')
  })

  it('names the repository without its owner in a list of several, and the day when asked', () => {
    const row = renderToStaticMarkup(<LogRow line={line} open={false} onToggle={() => {}} fleet dated />)
    expect(row).toContain('r / test-shard-2</span>')
    expect(row).toMatch(/Dec 18 \d\d:00:00/)
  })

  it('leaves out the marker GitHub puts before an error', () => {
    const marked = { ...line, text: '##[error]Process completed with exit code 1.' }
    const row = renderToStaticMarkup(<LogRow line={marked} open={false} onToggle={() => {}} />)
    expect(row).toContain('truncate">Process completed')
  })

  it('shows the whole text once the row is open and drops the tooltip', () => {
    expect(open).toContain('FAIL internal/store\nexit status 1')
    expect(open).not.toContain('aria-describedby=')
  })
})

describe('Facets', () => {
  const html = renderToStaticMarkup(
    <Facets
      facets={{ job: [{ value: 'a-very-long-job-name-that-the-list-cuts', count: 12 }] }}
      query=""
      onToggle={() => {}}
    />,
  )
  it('names a cut value in the kit tooltip, never in a native title', () => {
    expect(html).not.toContain(' title="')
    expect(html).toContain('a-very-long-job-name-that-the-list-cuts')
    expect(html).toContain('aria-describedby=')
  })
})
