import { startOf } from './visits'

export type Decision = '' | 'allow' | 'deny'

export type AuditFilters = {
  actor: string
  action: string
  decision: Decision
  resource: string
  since: string
  until: string
}

export const emptyFilters: AuditFilters = {
  actor: '',
  action: '',
  decision: '',
  resource: '',
  since: '',
  until: '',
}

const base = '#/settings/audit'

const queryOf = (hash: string): URLSearchParams => {
  const at = hash.indexOf('?')
  return new URLSearchParams(at === -1 ? '' : hash.slice(at + 1))
}

const date = (v: string | null): string => (v !== null && /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : '')

/** Reads the audit filters from a hash such as `#/settings/audit?actor=ana&decision=deny`. */
export const readFilters = (hash: string): AuditFilters => {
  const q = queryOf(hash)
  const decision = q.get('decision')
  return {
    actor: q.get('actor') ?? '',
    action: q.get('action') ?? '',
    decision: decision === 'allow' || decision === 'deny' ? decision : '',
    resource: q.get('resource') ?? '',
    since: date(q.get('since')),
    until: date(q.get('until')),
  }
}

export const filterParams = (f: AuditFilters): Record<string, string> =>
  Object.fromEntries(Object.entries(f).filter(([, v]) => v !== ''))

/** What the server is asked for: a date is the whole day where the reader is, so its bounds go as instants. */
export const askedParams = (f: AuditFilters, zone: string): Record<string, string> => ({
  ...filterParams(f),
  ...(f.since ? { since: startOf(f.since, zone) } : {}),
  ...(f.until ? { until: startOf(f.until, zone, 1) } : {}),
})

/** The hash that holds exactly the non-empty filters. */
export const filtersHash = (f: AuditFilters): string => {
  const q = new URLSearchParams(filterParams(f)).toString()
  return q ? `${base}?${q}` : base
}

export const isFiltered = (f: AuditFilters): boolean => Object.keys(filterParams(f)).length > 0
