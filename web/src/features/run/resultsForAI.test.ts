import { describe, expect, it } from 'vite-plus/test'
import type { Diagnosis, Failure } from '../diagnosis/types'
import { resultsForAI } from './resultsForAI'

const analysis = { findings: [] }

const fail = (id: string): Failure => ({
  id,
  job_id: 1,
  kind: 'build',
  title: id,
  message: '',
  excerpt: null,
  hint: '',
})

const failures = (...ids: string[]): Diagnosis => ({
  failures: ids.map(fail),
  annotations: null,
  delivery: null,
})

const tests = { causes: [], total: 0 }

describe('the results of a run for an assistant', () => {
  it('start with what failed, in the order of the Failures tab', () => {
    const text = resultsForAI(analysis, { failures: failures('root', 'later'), tests })
    expect(text).toMatch(/^\{\s*"failures": \[/)
    expect(text.indexOf('"root"')).toBeLessThan(text.indexOf('"later"'))
  })

  it('carry the causes of the failed tests, and how many there are in all', () => {
    const cause = { framework: 'go', error: { message: 'unexpected EOF' }, tests: [] }
    expect(
      JSON.parse(resultsForAI(analysis, { failures: failures(), tests: { causes: [cause], total: 31 } })),
    ).toEqual({
      findings: [],
      tests: { causes: [cause], causes_total: 31 },
    })
  })

  it('are the analysis alone when nothing failed', () => {
    expect(JSON.parse(resultsForAI(analysis, { failures: failures(), tests }))).toEqual({ findings: [] })
  })

  it('say what is missing when it could not be read, so silence is never taken for green', () => {
    const read: unknown = JSON.parse(resultsForAI(analysis, { failures: undefined, tests: undefined }))
    expect(read).toHaveProperty('failures.error')
    expect(read).toHaveProperty('tests.error')
  })
})
