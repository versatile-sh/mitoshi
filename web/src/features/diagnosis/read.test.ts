import { describe, expect, it } from 'vite-plus/test'
import { readDiagnosis } from './read'

const base = { id: 'f1', job_id: 4, kind: 'test', title: 'TestX', message: 'boom', excerpt: ['a'], hint: '' }

describe('readDiagnosis', () => {
  it('keeps the collapsed count and the jobs of an identical failure', () => {
    const d = readDiagnosis({ failures: [{ ...base, job_ids: [4, 5, 6], count: 3 }] })
    expect(d.failures?.[0]).toMatchObject({ job_ids: [4, 5, 6], count: 3, gate: false })
  })
  it('flags a gate failure and keeps its upstream failures', () => {
    const d = readDiagnosis({ failures: [{ ...base, id: 'g', kind: 'gate', upstream: ['f1', 'f2'] }] })
    expect(d.failures?.[0]).toMatchObject({ kind: 'gate', gate: true, upstream: ['f1', 'f2'] })
  })
  it('leaves the four fields out of a plain failure', () => {
    const f = readDiagnosis({ failures: [base] }).failures?.[0]
    expect(f).toBeDefined()
    expect(f).not.toHaveProperty('job_ids')
    expect(f).not.toHaveProperty('count')
    expect(f).not.toHaveProperty('upstream')
    expect(f?.gate).toBe(false)
  })
  it('drops malformed entries and unknown kinds degrade to unknown', () => {
    const d = readDiagnosis({
      failures: [{ ...base, kind: 'nope', job_ids: [1, 'x', 2.5], upstream: [1, 'a'] }, { id: 'z' }, 7],
      annotations: [{ job_id: 1, level: 'bad', message: 'm' }],
      delivery: [{ kind: 'rate_limited', detail: 'd', at: 't' }, { kind: 'x' }],
    })
    expect(d.failures).toHaveLength(1)
    expect(d.failures?.[0]).toMatchObject({ kind: 'unknown', job_ids: [1], upstream: ['a'] })
    expect(d.annotations).toEqual([])
    expect(d.delivery).toEqual([{ kind: 'rate_limited', detail: 'd', at: 't' }])
  })
  it('keeps how old it is and whether it is being checked', () => {
    expect(readDiagnosis({ at: '2026-12-22T10:00:00Z', reading: 1 })).toMatchObject({
      at: '2026-12-22T10:00:00Z',
      reading: 1,
    })
  })
  it('turns a body that is not a diagnosis into an empty one', () => {
    expect(readDiagnosis(null)).toEqual({ failures: null, annotations: null, delivery: null })
  })
  it('keeps the quarantined mark only when it is true', () => {
    const d = readDiagnosis({
      failures: [
        { ...base, quarantined: true },
        { ...base, id: 'f2', quarantined: 'yes' },
      ],
    })
    expect(d.failures?.[0]?.quarantined).toBe(true)
    expect(d.failures?.[1]).not.toHaveProperty('quarantined')
  })
})
