import { describe, expect, it } from 'vite-plus/test'
import recorded from '../../../public/demo/run/e2e/replay/44db60526874461f2d9192e519062157.json'
import { readReplay, readSource } from './read'

describe('the recording of an attempt', () => {
  it('is read with its steps, pages, console and requests', () => {
    const r = readReplay(recorded)
    expect(r).toMatchObject({ tool: 'playwright', failed: 18, missing: [], cut: [] })
    expect([r.steps.length, r.pages.length, r.requests.length]).toEqual([18, 16, 18])
    expect(r.steps[14]).toMatchObject({ kind: 'action', name: 'Click', point: { x: 938.32, y: 579.5 } })
    expect(r.steps[17]?.error).toContain('Payment pending')
    expect(r.requests.filter((q) => q.status === 404)).toHaveLength(1)
  })

  it('becomes an empty one from a body that is none, without a throw', () => {
    for (const body of [null, 7, 'x', [], { steps: 'x', pages: {}, requests: [null, 3], console: [[]] }])
      expect(readReplay(body)).toMatchObject({ steps: [], pages: [], failed: 0, missing: [] })
  })

  it('takes only what it knows of a step, a message and a request', () => {
    const r = readReplay({
      steps: [{ kind: 'evil', name: 5, point: { x: '1', y: 2 }, error: {}, source: 'x' }],
      console: [{ level: 'shout', text: 'a' }],
      requests: [{ kind: 'evil', status: '200', timing: 'x' }],
      missing: ['pages', 'evil'],
    })
    expect(r.steps[0]).toMatchObject({ kind: 'action', name: '', point: null, error: '', source: [] })
    expect(r.console[0]?.level).toBe('log')
    expect(r.requests[0]).toMatchObject({ kind: 'other', status: 0, size_bytes: -1, timing: { wait: -1 } })
    expect(r.missing).toEqual(['pages'])
  })

  it('has the text of a source file, or none', () => {
    expect(readSource({ path: 'a.ts', text: 'let a' })).toBe('let a')
    expect(readSource(null)).toBe('')
  })
})
