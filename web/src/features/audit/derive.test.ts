import { describe, expect, it } from 'vite-plus/test'
import {
  actionTone,
  categoryCounts,
  categoryOf,
  filterAudit,
  isDenied,
  readAudit,
  stamp,
  type AuditEntry,
} from './derive'

const e = (action: string, detail?: string, over: Partial<AuditEntry> = {}): AuditEntry => ({
  t: '2026-12-18T10:00:00Z',
  actor: 'sub-1/ana',
  action,
  target: 'versatile-sh/vtc',
  ...(detail ? { detail } : {}),
  ...over,
})

describe('readAudit', () => {
  it('returns nothing for a non array body', () => {
    expect(readAudit({ error: 'x' })).toEqual([])
  })

  it('drops invalid rows and sorts newest first', () => {
    const rows = readAudit([
      { t: '2026-12-18T09:00:00Z', actor: 'a', action: 'login', target: '' },
      { t: 'bad', actor: 'b', action: 'login', target: '' },
      { t: '2026-12-18T11:00:00Z', actor: 'c', action: 'logout', target: '', detail: 'ok' },
      'junk',
    ])
    expect(rows.map((r) => r.actor)).toEqual(['c', 'a'])
    expect(rows[0]?.detail).toBe('ok')
    expect(rows[1]).not.toHaveProperty('detail')
  })
})

describe('categories', () => {
  it.each([
    ['read_runs', 'reads'],
    ['export', 'reads'],
    ['login', 'signin'],
    ['link', 'signin'],
    ['logout', 'signin'],
    ['webhook_purge', 'admin'],
    ['audit_read', 'admin'],
  ])('%s is %s', (action, want) => {
    expect(categoryOf(e(action))).toBe(want)
  })

  it.each([
    ['deny detail', e('read_runs', 'deny rule=x reason=y'), true],
    ['failed action', e('login_failed'), true],
    ['allow detail', e('read_runs', 'allow rule=x reason=y'), false],
  ])('isDenied: %s', (_name, entry, want) => {
    expect(isDenied(entry)).toBe(want)
  })

  it('tones denials as danger', () => {
    expect(actionTone(e('read_runs', 'deny rule=a'))).toBe('danger')
    expect(actionTone(e('read_runs', 'allow rule=a'))).toBe('ok')
    expect(actionTone(e('login'))).toBe('info')
    expect(actionTone(e('audit_read'))).toBe('accent')
  })
})

describe('filterAudit and counts', () => {
  const rows = [
    e('read_runs', 'allow rule=eng', { actor: 'x/ana' }),
    e('read_runs', 'deny rule=infra', { actor: 'x/bob' }),
    e('login', undefined, { actor: 'x/bob' }),
  ]

  it.each([
    ['all', '', 3],
    ['denied', '', 1],
    ['reads', '', 2],
    ['signin', '', 1],
    ['all', 'BOB', 2],
    ['reads', 'bob', 1],
    ['admin', '', 0],
  ] as const)('category %s search %j gives %i', (category, search, want) => {
    expect(filterAudit(rows, category, search)).toHaveLength(want)
  })

  it('counts by category', () => {
    expect(categoryCounts(rows)).toEqual({ all: 3, denied: 1, reads: 2, signin: 1, admin: 0 })
  })
})

describe('stamp', () => {
  it('formats a UTC timestamp to the second', () => {
    expect(stamp('2026-12-18T14:02:11Z')).toBe('2026-12-18 14:02:11')
  })
})
