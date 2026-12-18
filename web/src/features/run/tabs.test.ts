import { describe, expect, it } from 'vite-plus/test'
import { resolveTab, tabHash, tabParam } from './tabs'

describe('tabParam', () => {
  it('reads a known tab from the hash query', () => {
    expect(tabParam('#/run/o/r/1/1?tab=jobs')).toBe('jobs')
    expect(tabParam('#/run/o/r/1/1?job=3&tab=insights')).toBe('insights')
    expect(tabParam('#/run/o/r/1/1?tab=nope')).toBeNull()
    expect(tabParam('#/run/o/r/1/1')).toBeNull()
  })
})

describe('resolveTab', () => {
  it('defaults to the summary', () => {
    expect(resolveTab('#/run/o/r/1/1', {}, true)).toBe('summary')
  })
  it('sends a log deep link to the failures tab and a job link to the jobs tab', () => {
    expect(resolveTab('#/run/o/r/1/1?job=3&line=9', { job: 3, line: 9 }, false)).toBe('failures')
    expect(resolveTab('#/run/o/r/1/1?job=3', { job: 3 }, false)).toBe('jobs')
  })
  it('lets an explicit tab win, and drops shards when there are none', () => {
    expect(resolveTab('#/run/o/r/1/1?tab=pipeline&job=3', { job: 3 }, false)).toBe('pipeline')
    expect(resolveTab('#/run/o/r/1/1?tab=shards', {}, false)).toBe('summary')
    expect(resolveTab('#/run/o/r/1/1?tab=shards', {}, true)).toBe('shards')
  })
})

describe('tabHash', () => {
  it('keeps the summary url clean', () => {
    const r = { repo: 'o/r', id: 5, attempt: 2 }
    expect(tabHash(r, 'summary')).toBe('#/run/o/r/5/2')
    expect(tabHash(r, 'jobs')).toBe('#/run/o/r/5/2?tab=jobs')
  })
})
