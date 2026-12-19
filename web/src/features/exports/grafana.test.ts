import { describe, expect, it } from 'vite-plus/test'
import { exportsNotice, grafanaUrl, runsBeforeExport, sinksLabel } from './grafana'

const filters = { repo: 'acme/web', workflows: ['ci'], refs: ['default'], from: 1_000, to: 2_000 }

describe('grafanaUrl', () => {
  it('carries the repository, filters and window as dashboard variables', () => {
    const url = new URL(grafanaUrl('https://grafana.example.com/d/mitoshi-ci-fleet', filters) ?? '')
    expect(url.pathname).toBe('/d/mitoshi-ci-fleet')
    expect(url.searchParams.get('var-org')).toBe('acme')
    expect(url.searchParams.get('var-repo')).toBe('web')
    expect(url.searchParams.getAll('var-workflow')).toEqual(['ci'])
    expect(url.searchParams.getAll('var-ref_class')).toEqual(['default'])
    expect(url.searchParams.get('from')).toBe('1000')
    expect(url.searchParams.get('to')).toBe('2000')
  })
  it('repeats a variable for each picked value and omits an empty one', () => {
    const url = new URL(
      grafanaUrl('https://g.example.com/d/x', { ...filters, workflows: ['ci', 'e2e'], refs: [] }) ?? '',
    )
    expect(url.searchParams.getAll('var-workflow')).toEqual(['ci', 'e2e'])
    expect(url.searchParams.has('var-ref_class')).toBe(false)
  })
  it('encodes values instead of splicing them into the address', () => {
    const out = grafanaUrl('https://g.example.com/d/x', { ...filters, workflows: ['a&b=c #1'] }) ?? ''
    expect(new URL(out).searchParams.getAll('var-workflow')).toEqual(['a&b=c #1'])
    expect(new URL(out).searchParams.has('b')).toBe(false)
  })
  it('keeps the query the base already has and replaces what it owns', () => {
    const out = grafanaUrl('https://g.example.com/d/x?orgId=2&from=5&var-repo=old', filters) ?? ''
    const q = new URL(out).searchParams
    expect(q.get('orgId')).toBe('2')
    expect(q.getAll('from')).toEqual(['1000'])
    expect(q.getAll('var-repo')).toEqual(['web'])
  })
  it('drops credentials from the base', () => {
    const out = grafanaUrl('https://user:secret@g.example.com/d/x', filters) ?? ''
    expect(out).not.toContain('secret')
    expect(out).not.toContain('user:')
  })
  it('refuses a missing, malformed or non-http base', () => {
    expect(grafanaUrl(undefined, filters)).toBeNull()
    expect(grafanaUrl('not a url', filters)).toBeNull()
    expect(grafanaUrl('javascript:alert(1)', filters)).toBeNull()
  })
})

describe('exportsNotice', () => {
  it('is null without exports or without a usable start', () => {
    expect(exportsNotice({})).toBeNull()
    expect(exportsNotice({ exports: { prometheus: true } })).toBeNull()
    expect(exportsNotice({ exports: { since: 'soon' } })).toBeNull()
  })
  it('reads the start, the count and the link', () => {
    const n = exportsNotice({
      exports: {
        prometheus: true,
        otlp: true,
        since: '2026-12-18T00:00:00Z',
        observed: 12,
        grafana_url: 'https://g.example.com/d/x',
      },
    })
    expect(n).toMatchObject({ observed: 12, grafanaUrl: 'https://g.example.com/d/x' })
    expect(n?.since).toBe(Date.parse('2026-12-18T00:00:00Z'))
    expect(n && sinksLabel(n)).toBe('Prometheus and OTLP')
  })
})

describe('runsBeforeExport', () => {
  it('counts completed runs that ended before the exporters started', () => {
    const since = Date.parse('2026-12-18T12:00:00Z')
    const runs = [
      { created_at: '2026-12-18T10:00:00Z', duration_s: 60, status: 'completed' },
      { created_at: '2026-12-18T11:59:00Z', duration_s: 600, status: 'completed' },
      { created_at: '2026-12-18T13:00:00Z', duration_s: 60, status: 'completed' },
      { created_at: '2026-12-18T09:00:00Z', duration_s: 60, status: 'in_progress' },
    ]
    expect(runsBeforeExport(runs, since)).toBe(1)
  })
})
