import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Facets, type FacetsProps } from './Facets'
import { LogRow, type LogRowProps } from './LogRow'
import { RepeatRow } from './RepeatRow'
import { repeatsOf } from './repeats'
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

const row = (over: Partial<LogRowProps> = {}): string =>
  renderToStaticMarkup(<LogRow id="a" line={line} zone="UTC" {...over} />)

const wordsOf = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ')

describe('LogRow', () => {
  it('says when, how bad, where and what first, on one row', () => {
    const html = row()
    expect(html).toContain('10:00:00')
    expect(html).toContain('>error</span>')
    expect(html).toContain('test-shard-2 / Run tests')
    expect(html).toContain('<span class="clip">FAIL internal/store</span>')
    expect(wordsOf(html)).not.toContain('exit status 1')
  })

  it('counts the lines it does not show outside the text that may be cut', () => {
    expect(row()).toContain('<span class="lg-more">+1 line</span>')
  })

  it('has no tooltip of the browser', () => {
    expect(row()).not.toContain(' title="')
  })

  it('names the repository without its owner in a list of several, and the day when asked', () => {
    const html = row({ fleet: true, dated: true })
    expect(html).toContain('r / test-shard-2')
    expect(html).toContain('Dec 18 10:00:00')
  })

  it('leaves out the marker GitHub puts before an error', () => {
    const html = row({ line: { ...line, text: '##[error]Process completed with exit code 1.' } })
    expect(html).toContain('clip">Process completed')
  })

  it('is marked and stays one row while it is open beside the list', () => {
    const html = row({ picked: true, onPick: () => {} })
    expect(html).toContain('aria-expanded="true"')
    expect(html).toContain('is-open')
    expect(wordsOf(html)).not.toContain('exit status 1')
  })
})

describe('RepeatRow', () => {
  const twice = repeatsOf([line, { ...line, run_id: 8, repo: 'o/web' }])

  it('says how often the line came and in how many repositories', () => {
    const html = renderToStaticMarkup(<RepeatRow r={twice[0]!} />)
    expect(html).toContain('2×')
    expect(html).toContain('2 repositories')
  })
})

const show = (over: Partial<FacetsProps>): string =>
  renderToStaticMarkup(
    <Facets fields={['level', 'job']} facets={{}} query="" onToggle={() => {}} {...over} />,
  )

describe('Facets', () => {
  it('gives each value a box and ticks the ones in the query', () => {
    const job = [
      { value: 'build', count: 12 },
      { value: 'lint', count: 3 },
    ]
    const html = show({ facets: { job }, query: 'job:lint' })
    expect(html.match(/aria-pressed="false"/g)).toHaveLength(1)
    expect(html.match(/aria-pressed="true"/g)).toHaveLength(1)
  })

  it('keeps what the query asks for when nothing matches, so it can be taken out again', () => {
    const html = show({ query: 'job:nowhere timeout' })
    expect(html).toContain('nowhere')
    expect(html).toContain('aria-pressed="true"')
  })

  it('says so when there is nothing to narrow by', () => {
    expect(show({ query: 'timeout' })).toContain('no field to narrow by')
  })
})
