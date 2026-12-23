import { describe, expect, it } from 'vite-plus/test'
import { askedWith, omittedNote, piecesOf, resultKind, stepLook, summarizeInput, toolLabel } from './steps'

describe('summarizeInput', () => {
  it('shows a few words from the input and never the whole of it', () => {
    expect(summarizeInput({ repo: 'o/r', branch: 'main', extra: 'ignored' })).toBe('o/r, main')
    expect(summarizeInput({ number: 9 })).toBe('#9')
  })

  it('never writes the id of a run or a job as if it were a number', () => {
    expect(summarizeInput({ url: 'https://github.com/o/r/actions/runs/123' })).toBe('o/r, run id 123')
    expect(summarizeInput({ repo: 'o/r', run_id: 55, job: 7 })).toBe('o/r, job id 7, run id 55')
  })

  it('leaves out the repository and the run that the whole conversation is about', () => {
    const about = { repo: 'o/r', run_id: 55 }
    expect(summarizeInput({ repo: 'o/r', run_id: 55 }, about)).toBe('')
    expect(summarizeInput({ repo: 'o/r', query: 'connection refused' }, about)).toBe('connection refused')
    expect(summarizeInput({ repo: 'x/y', run_id: 56 }, about)).toBe('x/y, run id 56')
  })

  it('names the repository of two compared runs once, and not at all when the conversation is about it', () => {
    const runs = {
      url_a: 'https://github.com/o/r/actions/runs/123',
      url_b: 'https://github.com/o/r/actions/runs/124',
    }
    expect(summarizeInput(runs)).toBe('o/r, run id 123, run id 124')
    expect(summarizeInput(runs, { repo: 'o/r' })).toBe('run id 123, run id 124')
  })

  it('clips a long value and tolerates an input that is not an object', () => {
    expect(summarizeInput({ query: 'x'.repeat(100) }).length).toBeLessThanOrEqual(40)
    expect(summarizeInput(null)).toBe('')
    expect(summarizeInput('text')).toBe('')
  })
})

describe('askedWith', () => {
  it('writes every value beside its name, and nothing for a step without input', () => {
    expect(askedWith({ repo: 'o/r', limit: 5, labels: ['a', 'b'] })).toBe(
      'repo: o/r, limit: 5, labels: ["a","b"]',
    )
    expect(askedWith({})).toBe('')
    expect(askedWith(undefined)).toBe('')
  })

  it('cuts an input that would fill the panel', () => {
    expect(askedWith({ query: 'x'.repeat(5000) }).length).toBeLessThan(700)
  })
})

const step = (callId: string) => ({ callId, tool: 'get_run', input: {}, outcome: null })

describe('piecesOf', () => {
  it('puts the steps that follow each other into one list and keeps the order of the text', () => {
    const pieces = piecesOf([
      { kind: 'tool', step: step('a') },
      { kind: 'tool', step: step('b') },
      { kind: 'text', text: 'So far.' },
      { kind: 'tool', step: step('c') },
    ])
    expect(pieces.map((p) => (p.kind === 'text' ? p.text : p.steps.map((s) => s.callId)))).toEqual([
      ['a', 'b'],
      'So far.',
      ['c'],
    ])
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
