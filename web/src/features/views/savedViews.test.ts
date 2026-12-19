import { describe, expect, it } from 'vite-plus/test'
import { readVariables } from '../../app/variables'
import {
  MAX_NAME,
  MAX_VIEWS,
  applyView,
  captureView,
  nameProblem,
  parseViews,
  viewDetail,
  type SavedView,
} from './savedViews'

const preset = { kind: 'preset', preset: '7d' } as const

const view = (name: string, over: Partial<SavedView> = {}): SavedView => ({
  name,
  time: preset,
  vars: {},
  ...over,
})

describe('nameProblem', () => {
  it('accepts a name of 1 to 40 characters', () => {
    expect(nameProblem('main only', [])).toBeNull()
    expect(nameProblem('x', [])).toBeNull()
    expect(nameProblem('x'.repeat(MAX_NAME), [])).toBeNull()
  })
  it('rejects an empty or blank name', () => {
    expect(nameProblem('', [])).not.toBeNull()
    expect(nameProblem('   ', [])).not.toBeNull()
  })
  it('rejects a name over 40 characters', () => {
    expect(nameProblem('x'.repeat(MAX_NAME + 1), [])).not.toBeNull()
  })
  it('rejects a duplicate whatever its case or padding', () => {
    expect(nameProblem(' MAIN only ', [view('main only')])).not.toBeNull()
  })
  it('rejects a twenty-first view', () => {
    const full = Array.from({ length: MAX_VIEWS }, (_, i) => view(`v${i}`))
    expect(nameProblem('one more', full)).toContain('20')
  })
})

describe('parseViews', () => {
  it('returns nothing for missing or broken storage', () => {
    expect(parseViews(null)).toEqual([])
    expect(parseViews('{')).toEqual([])
    expect(parseViews('{"a":1}')).toEqual([])
  })
  it('keeps well-formed views and drops the rest', () => {
    const raw = JSON.stringify([
      view('ok', { vars: { branch: ['main'], ref: ['default'] } }),
      { name: '', time: preset, vars: {} },
      { name: 'no-time', vars: {} },
      { name: 'bad-range', time: { kind: 'preset', preset: '9y' }, vars: {} },
      view('OK'),
      view('x'.repeat(MAX_NAME + 1)),
    ])
    expect(parseViews(raw).map((v) => v.name)).toEqual(['ok'])
    expect(parseViews(raw)[0]?.vars).toEqual({ branch: ['main'], ref: ['default'] })
  })
  it('keeps a custom range only when it runs forward', () => {
    const good = { kind: 'custom', from: '2026-12-01T00:00:00Z', to: '2026-12-02T00:00:00Z' }
    const bad = { kind: 'custom', from: '2026-12-02T00:00:00Z', to: '2026-12-01T00:00:00Z' }
    const parsed = parseViews(
      JSON.stringify([
        { name: 'a', time: good, vars: {} },
        { name: 'b', time: bad, vars: {} },
      ]),
    )
    expect(parsed.map((v) => v.name)).toEqual(['a'])
  })
  it('caps the list at twenty', () => {
    const raw = JSON.stringify(Array.from({ length: 30 }, (_, i) => view(`v${i}`)))
    expect(parseViews(raw)).toHaveLength(MAX_VIEWS)
  })
  it('ignores values that are not strings', () => {
    const raw = JSON.stringify([
      { name: 'a', time: preset, vars: { branch: ['main', 3, ''], event: 'push' } },
    ])
    expect(parseViews(raw)[0]?.vars).toEqual({ branch: ['main'] })
  })
})

describe('captureView', () => {
  it('keeps only the keys offered and the filters that are set', () => {
    const vars = readVariables('?var-repo=o/a&var-branch=main&var-ref=pr')
    const v = captureView('  mine ', vars, preset, ['workflow', 'branch', 'ref'])
    expect(v.name).toBe('mine')
    expect(v.vars).toEqual({ branch: ['main'], ref: ['pr'] })
    expect(v.vars.repo).toBeUndefined()
  })
})

describe('applyView', () => {
  it('replaces the offered filters, leaves the others and sets the range', () => {
    const q = new URLSearchParams('?var-repo=o/a&var-branch=old&var-actor=bob&range=24h')
    applyView(q, view('v', { vars: { branch: ['main'], ref: ['default'] } }), [
      'workflow',
      'branch',
      'actor',
      'ref',
    ])
    expect(q.getAll('var-repo')).toEqual(['o/a'])
    expect(q.getAll('var-branch')).toEqual(['main'])
    expect(q.has('var-actor')).toBe(false)
    expect(q.getAll('var-ref')).toEqual(['default'])
    expect(q.get('range')).toBe('7d')
  })
})

describe('viewDetail', () => {
  it('counts the filters and names the range', () => {
    expect(viewDetail(view('a'))).toBe('No filters · 7d')
    expect(viewDetail(view('a', { vars: { branch: ['main'] } }))).toBe('1 filter · 7d')
    expect(viewDetail(view('a', { vars: { branch: ['main'], ref: ['pr'] } }))).toBe('2 filters · 7d')
  })
})
