import { describe, expect, it } from 'vite-plus/test'
import { omittedNote, resultKind, stepLook, summarizeInput, toolLabel } from './steps'

describe('summarizeInput', () => {
  it('shows a few words from the input and never the whole of it', () => {
    expect(summarizeInput({ repo: 'o/r', branch: 'main', extra: 'ignored' })).toBe('o/r · main')
    expect(summarizeInput({ url: 'https://github.com/o/r/actions/runs/123' })).toBe('o/r #123')
    expect(summarizeInput({ number: 9 })).toBe('#9')
    expect(summarizeInput({ repo: 'o/r', run_id: 55, test: 'ab12' })).toBe('o/r · #55')
  })

  it('clips a long value and tolerates an input that is not an object', () => {
    expect(summarizeInput({ query: 'x'.repeat(100) }).length).toBeLessThanOrEqual(40)
    expect(summarizeInput(null)).toBe('')
    expect(summarizeInput('text')).toBe('')
  })
})

describe('toolLabel and resultKind', () => {
  it('names known tools and passes an unknown one through', () => {
    expect(toolLabel('list_runs')).toBe('List runs')
    expect(toolLabel('brand_new_tool')).toBe('brand_new_tool')
    expect(toolLabel('constructor')).toBe('constructor')
  })

  it('prefers the kind the server named, then the tool mapping', () => {
    expect(resultKind('list_runs', 'finding')).toBe('finding')
    expect(resultKind('get_pr', null)).toBe('pr_checks')
    expect(resultKind('brand_new_tool', null)).toBeNull()
  })
})

describe('stepLook and omittedNote', () => {
  it('runs while there is no result and a turn is live', () => {
    expect(stepLook(null, true)).toBe('running')
    expect(stepLook(null, false)).toBe('idle')
    expect(stepLook({ status: 'data', kind: null, data: 1 }, false)).toBe('done')
    expect(stepLook({ status: 'error', kind: null, code: 'limit' }, false)).toBe('failed')
  })

  it('sends a fix prompt to the Results for AI button of the run page', () => {
    expect(omittedNote('get_fix_prompt')).toMatch(/Results for AI/)
    expect(omittedNote('list_runs')).not.toMatch(/Results for AI/)
  })
})
