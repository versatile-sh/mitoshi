import { describe, expect, it } from 'vite-plus/test'
import { actionTone, chainLook, isDenied, readAuditPage, readChain, stamp, type AuditEntry } from './derive'
import { emptyFilters, filtersHash, isFiltered, readFilters } from './filters'

const entry = (over: Partial<AuditEntry> = {}): AuditEntry => ({
  seq: 1,
  tenant: 'o',
  t: '2026-12-18T10:00:00Z',
  actor: 'sub-1/ana',
  action: 'read_runs',
  target: 'o/web',
  decision: '',
  hash: 'h',
  ...over,
})

describe('readAuditPage', () => {
  it('returns an empty page for a body without entries', () => {
    expect(readAuditPage({ error: 'x' })).toEqual({ entries: [], next: '', more: false })
    expect(readAuditPage([])).toEqual({ entries: [], next: '', more: false })
  })

  it('keeps the order, drops rows with a bad time and carries the cursor', () => {
    const page = readAuditPage({
      entries: [
        {
          seq: 2,
          tenant: 'o',
          t: '2026-12-18T09:00:00Z',
          actor: 'a',
          action: 'login',
          target: '',
          hash: 'x',
        },
        { seq: 1, t: 'bad', actor: 'b' },
        {
          seq: 3,
          tenant: 'o',
          t: '2026-12-18T08:00:00Z',
          action: 'read_runs',
          detail: 'deny rule=r',
          decision: 'deny',
        },
      ],
      next: 'abc',
      more: true,
    })
    expect(page.entries.map((e) => e.seq)).toEqual([2, 3])
    expect(page.entries[1]?.decision).toBe('deny')
    expect(page.next).toBe('abc')
    expect(page.more).toBe(true)
  })
})

describe('readChain and chainLook', () => {
  it('reports an intact chain with its row count', () => {
    const r = readChain({
      ok: true,
      tenants: [
        { tenant: 'o', ok: true, entries: 12 },
        { tenant: '_system', ok: true, entries: 3 },
      ],
    })
    expect(chainLook(r)).toMatchObject({ tone: 'ok', label: 'Chain intact · 15' })
  })

  it('names the first broken row', () => {
    const r = readChain({
      ok: false,
      tenants: [{ tenant: 'o', ok: false, entries: 4, broken_seq: 2, reason: 'row does not match its hash' }],
    })
    expect(chainLook(r)).toMatchObject({ tone: 'danger', label: 'Chain broken at #2' })
    expect(chainLook(r).title).toContain('o:')
  })

  it('never claims intact when the top level flag is false', () => {
    expect(readChain({ ok: false, tenants: [{ tenant: 'o', ok: true, entries: 1 }] })?.ok).toBe(false)
  })

  it('handles pending and unreadable reports', () => {
    expect(chainLook(undefined).tone).toBe('neutral')
    expect(chainLook(readChain('nope')).label).toBe('Chain unknown')
  })

  it('mentions retention when the chain starts after pruned rows', () => {
    const r = readChain({ ok: true, tenants: [{ tenant: 'o', ok: true, entries: 2, anchored: true }] })
    expect(chainLook(r).title).toContain('retention')
  })
})

describe('row looks', () => {
  it('marks denied decisions and failed actions', () => {
    expect(isDenied(entry({ decision: 'deny' }))).toBe(true)
    expect(isDenied(entry({ action: 'login.failed' }))).toBe(true)
    expect(isDenied(entry({ decision: 'allow' }))).toBe(false)
  })

  it('picks a tone per kind', () => {
    expect(actionTone(entry({ decision: 'deny' }))).toBe('danger')
    expect(actionTone(entry({ decision: 'allow' }))).toBe('ok')
    expect(actionTone(entry({ action: 'login' }))).toBe('info')
    expect(actionTone(entry({ action: 'audit.export' }))).toBe('accent')
  })

  it('shows UTC time without the zone', () => {
    expect(stamp('2026-12-18T10:00:05.123Z')).toBe('2026-12-18 10:00:05')
  })
})

describe('filters in the hash', () => {
  it('round-trips only the non-empty filters', () => {
    const f = { ...emptyFilters, actor: 'ana', decision: 'deny' as const, since: '2026-12-01' }
    const hash = filtersHash(f)
    expect(hash).toBe('#/admin/audit?actor=ana&decision=deny&since=2026-12-01')
    expect(readFilters(hash)).toEqual(f)
  })

  it('drops an unknown decision and a malformed date', () => {
    expect(readFilters('#/admin/audit?decision=maybe&since=yesterday')).toEqual(emptyFilters)
  })

  it('has a bare hash when nothing is set', () => {
    expect(filtersHash(emptyFilters)).toBe('#/admin/audit')
    expect(isFiltered(emptyFilters)).toBe(false)
    expect(isFiltered({ ...emptyFilters, resource: 'o/web' })).toBe(true)
  })
})
