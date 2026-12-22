import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { NoReport } from './NoReport'
import type { CoverageNote } from './types'
import type { RunSummary } from '../../model/types'

type RunState = Pick<RunSummary, 'repo' | 'status' | 'conclusion'>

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

const over: RunState = { repo: 'o/r', status: 'completed', conclusion: 'success' }

const draw = (notes: CoverageNote[], run: Partial<RunState> = {}, sent = false): string =>
  renderToStaticMarkup(<NoReport run={{ ...over, ...run }} notes={notes} sent={sent} />).replaceAll(
    '&quot;',
    '"',
  )

describe('a run without a browser test', () => {
  it('says which reports are read and where the tests of other tools are', () => {
    const out = draw([])
    expect(out).toContain('No browser tests in this run')
    expect(out).toContain('Playwright blob report or the Cypress results')
    expect(out).toContain('href="#/r/o/r/insights"')
  })

  it('does not deny the browser tests whose results came while it ran', () => {
    const going = draw([], { status: 'in_progress', conclusion: '' }, true)
    expect(going).toContain('No report has arrived yet')
    expect(going).toContain('have no errors, steps or screenshots')
    expect(draw([], {}, true)).toContain('No report of these browser tests')
    expect(draw([], { conclusion: 'cancelled' }, true)).toContain('may not have uploaded a report')
    expect(draw([note({ count: 1, names: ['record'] })], {}, true)).toContain('No report of these')
  })

  it('says why its reports could not be read, never that it has none', () => {
    const out = draw([note({ reason: 'expired', artifact: 'blob-report-1' })])
    expect(out).toContain('blob-report-1 expired before it was read.')
    expect(out).not.toContain('No browser tests')
  })

  it('names the artifacts that were not opened and suggests none of them', () => {
    const out = draw([note({ count: 12, names: ['go-one', 'go-plan', 'jest-one', 'vtc'] })])
    expect(out).toContain(
      'Its 12 artifacts (go-one, go-plan, jest-one and 9 more) are not named like a Playwright or Cypress report, so they were not opened.',
    )
    expect(out).toContain('One of them is a report')
    expect(out).not.toContain('artifact_globs')
  })

  it('names the only artifact of a run', () => {
    expect(draw([note({ count: 1, names: ['record'] })])).toContain(
      'Its artifact record is not named like a Playwright or Cypress report, so it was not opened.',
    )
  })

  it.each([[[]], [[note({ count: 1, names: ['record'] })]]])(
    'says that a run was cancelled or is not over, and nothing about one that ended',
    (notes) => {
      expect(draw(notes, { conclusion: 'cancelled' })).toContain(
        'The run was cancelled, so its browser tests',
      )
      expect(draw(notes, { status: 'in_progress', conclusion: '' })).toContain('The run is not over')
      expect(draw(notes)).not.toMatch(/cancelled|not over/)
    },
  )
})
