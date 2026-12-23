import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../../model/types'
import type { Tried } from './effect'
import { TriedBand } from './TriedRuns'

const run = (id: number): RunSummary => ({
  provider: 'github',
  repo: 'acme/shop',
  id,
  attempt: 1,
  number: id,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  title: `Change ${id}`,
  actor: 'dev',
  url: '',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T12:00:00Z',
  duration_s: 60,
  findings: 0,
  jobs_done: 1,
  jobs_total: 1,
})

const tried: Tried = {
  runs: [run(2), run(1)],
  counts: [null, null],
  examples: [],
  text: 'It informs on every run and never raises a finding',
  note: '',
}

const band = (plain?: boolean): string =>
  renderToStaticMarkup(<TriedBand tried={tried} asking={false} errors={{}} {...(plain ? { plain } : {})} />)

describe('TriedBand', () => {
  it('has a mark for each of the last runs beside its sentence', () => {
    expect(band()).toContain(tried.text)
    expect(band().match(/class="fx-mark"/g)).toHaveLength(2)
  })

  it('has the sentence alone for what never flags a run', () => {
    expect(band(true)).toContain(tried.text)
    expect(band(true)).not.toContain('fx-mark')
  })
})
