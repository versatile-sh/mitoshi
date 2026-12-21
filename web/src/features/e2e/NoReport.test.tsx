import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { NoReport } from './NoReport'
import type { CoverageNote } from './types'

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  useHash: () => '',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { hash: '', search: '' })

const note = (over: Partial<CoverageNote>): CoverageNote => ({
  reason: 'other_names',
  artifact: '',
  framework: null,
  shard: 0,
  count: 0,
  names: [],
  patterns: ['*cypress*'],
  ...over,
})

const draw = (notes: CoverageNote[]): string =>
  renderToStaticMarkup(<NoReport repo="o/r" notes={notes} />).replaceAll('&quot;', '"')

describe('a run without a browser test', () => {
  it('says which reports are read and where the tests of other tools are', () => {
    const out = draw([])
    expect(out).toContain('No browser test report in this run')
    expect(out).toContain('Playwright blob report or the Cypress results')
    expect(out).toContain('href="#/r/o/r/insights"')
  })

  it('says why its reports could not be read, never that it has none', () => {
    const out = draw([note({ reason: 'expired', artifact: 'blob-report-1' })])
    expect(out).toContain('blob-report-1 expired before it was read.')
    expect(out).not.toContain('No browser test report')
  })

  it('names the artifacts that were not opened and gives the configuration that reads them', () => {
    const out = draw([note({ count: 12, names: ['record-1', 'record-2', 'record-3', 'plan'] })])
    expect(out).toContain(
      'None of its 12 artifacts has a name that is read: record-1, record-2, record-3 and 9 more.',
    )
    expect(out).toContain('artifact_globs:\n    - "*cypress*"\n    - "record-*"')
    expect(out).toContain('Artifact with the report')
  })

  it('asks for no choice when the run has one artifact', () => {
    const out = draw([note({ count: 1, names: ['record'] })])
    expect(out).toContain('Its only artifact, record, does not have a name that is read.')
    expect(out).not.toContain('Artifact with the report')
  })
})
