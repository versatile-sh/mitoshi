import { describe, expect, it } from 'vite-plus/test'
import { resultsForAI } from './resultsForAI'

const analysis = { findings: [] }

describe('the results of a run for an assistant', () => {
  it('carry the causes of the failed tests, and how many there are in all', () => {
    const cause = { framework: 'go', error: { message: 'unexpected EOF' }, tests: [] }
    expect(JSON.parse(resultsForAI(analysis, { causes: [cause], total: 31 }))).toEqual({
      findings: [],
      tests: { causes: [cause], causes_total: 31 },
    })
  })

  it('are the analysis alone when no test failed', () => {
    expect(JSON.parse(resultsForAI(analysis, { causes: [], total: 0 }))).toEqual({ findings: [] })
  })

  it('say that the tests are missing when they could not be read, so silence is never taken for green', () => {
    expect(JSON.parse(resultsForAI(analysis, undefined))).toHaveProperty('tests.error')
  })
})
