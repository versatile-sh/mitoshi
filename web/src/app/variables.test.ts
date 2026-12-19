import { describe, expect, it } from 'vite-plus/test'
import type { RunSummary } from '../model/types'
import { activeCount, matchesRun, readVariables, writeVariable } from './variables'

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/a',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  branch: 'main',
  event: 'push',
  actor: 'maria',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T10:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

describe('readVariables', () => {
  it('reads repeated parameters as a multi-select', () => {
    const v = readVariables('?var-repo=o/a&var-repo=o/b&var-branch=main')
    expect(v.repo).toEqual(['o/a', 'o/b'])
    expect(v.branch).toEqual(['main'])
    expect(v.actor).toEqual([])
  })
})

describe('writeVariable', () => {
  it('replaces the values of one variable and keeps the rest', () => {
    const q = new URLSearchParams('?var-repo=o/a&range=7d')
    writeVariable(q, 'repo', ['o/b', 'o/c'])
    expect(q.getAll('var-repo')).toEqual(['o/b', 'o/c'])
    expect(q.get('range')).toBe('7d')
    writeVariable(q, 'repo', [])
    expect(q.has('var-repo')).toBe(false)
  })
})

describe('matchesRun', () => {
  it('keeps every run when no variable is set', () => {
    expect(matchesRun(run({}), readVariables(''))).toBe(true)
  })
  it('requires a match on every variable that is set', () => {
    const v = readVariables('?var-workflow=ci&var-branch=main&var-branch=dev')
    expect(matchesRun(run({}), v)).toBe(true)
    expect(matchesRun(run({ workflow: 'lint' }), v)).toBe(false)
    expect(matchesRun(run({ branch: 'dev' }), v)).toBe(true)
    expect(matchesRun(run({ branch: 'x' }), v)).toBe(false)
  })
})

describe('ref variable', () => {
  it('reads var-ref as a multi-select', () => {
    expect(readVariables('?var-ref=default&var-ref=pr').ref).toEqual(['default', 'pr'])
    expect(readVariables('').ref).toEqual([])
  })
  it('keeps the runs of the chosen branch types', () => {
    const v = readVariables('?var-ref=default')
    expect(matchesRun(run({ branch: 'main', event: 'push' }), v)).toBe(true)
    expect(matchesRun(run({ branch: 'main', event: 'pull_request' }), v)).toBe(false)
    expect(matchesRun(run({ branch: 'x', event: 'push' }), v)).toBe(false)
  })
  it('trusts the class the server stamped over the local rule', () => {
    const v = readVariables('?var-ref=other')
    expect(matchesRun(run({ branch: 'main', event: 'push', ref_class: 'other' }), v)).toBe(true)
  })
  it('keeps pull requests and others together when both are picked', () => {
    const v = readVariables('?var-ref=pr&var-ref=other')
    expect(matchesRun(run({ event: 'pull_request' }), v)).toBe(true)
    expect(matchesRun(run({ branch: 'dev', event: 'push' }), v)).toBe(true)
    expect(matchesRun(run({ branch: 'main', event: 'push' }), v)).toBe(false)
  })
})

describe('activeCount', () => {
  it('counts the variables that have a value', () => {
    expect(activeCount(readVariables('?var-repo=a&var-repo=b&var-actor=x'))).toBe(2)
  })
})
