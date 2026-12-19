import { str } from '../../model/read'
import { isPlainRecord } from '../../lib/record'

export type ErasureScope = 'user' | 'repo' | 'org'

export type IdentityKind = 'login' | 'sub'

export type ErasureTarget = { scope: ErasureScope; kind: IdentityKind; value: string }

export type ErasureReport = {
  scope: ErasureScope
  target: string
  dryRun: boolean
  tables: { table: string; rows: number }[]
  blobs: number
  total: number
  confirm: string
  notes: string[]
}

export type ErasureRequest = { target: ErasureTarget; dryRun: boolean; confirm: string }

export const identityKind = (v: string): IdentityKind => (v === 'sub' ? 'sub' : 'login')

export const scopes: { value: ErasureScope; label: string }[] = [
  { value: 'user', label: 'Person' },
  { value: 'repo', label: 'Repository' },
  { value: 'org', label: 'Organisation' },
]

/** The path and JSON body of one erasure call; the identity field depends on the scope and the kind. */
export const erasureCall = (r: ErasureRequest): { path: string; body: Record<string, unknown> } => {
  const value = r.target.value.trim()
  const field = r.target.scope === 'user' ? r.target.kind : r.target.scope === 'repo' ? 'repo' : 'owner'
  return {
    path: `admin/erasure/${r.target.scope}`,
    body: { [field]: value, dry_run: r.dryRun, ...(r.dryRun ? {} : { confirm: r.confirm.trim() }) },
  }
}

const whole = (v: unknown): number => (typeof v === 'number' && Number.isInteger(v) && v >= 0 ? v : 0)

const scopeOf = (v: unknown): ErasureScope | null => (v === 'user' || v === 'repo' || v === 'org' ? v : null)

/** Narrows an erasure answer; null when the server sent something else. */
export const readErasure = (body: unknown): ErasureReport | null => {
  if (!isPlainRecord(body)) return null
  const scope = scopeOf(body['scope'])
  const tables = body['tables']
  if (!scope || typeof body['dry_run'] !== 'boolean') return null
  const rows = isPlainRecord(tables)
    ? Object.keys(tables)
        .map((table) => ({ table, rows: whole(tables[table]) }))
        .toSorted((a, b) => a.table.localeCompare(b.table))
    : []
  const notes = body['notes']
  return {
    scope,
    target: str(body['target']),
    dryRun: body['dry_run'],
    tables: rows,
    blobs: whole(body['blobs']),
    total: whole(body['total']),
    confirm: str(body['confirm']),
    notes: Array.isArray(notes) ? notes.filter((n): n is string => typeof n === 'string') : [],
  }
}

/** A real run is allowed only after a preview, and only once the operator typed the previewed name. */
export const canErase = (preview: ErasureReport | null, typed: string): boolean =>
  preview !== null &&
  preview.dryRun &&
  preview.confirm !== '' &&
  typed.trim().toLowerCase() === preview.confirm.toLowerCase()

/** Whether the target has what its scope needs before a preview can be asked for. */
export const targetReady = (t: ErasureTarget): boolean => {
  const v = t.value.trim()
  if (v === '') return false
  return t.scope !== 'repo' || /^[^/\s]+\/[^/\s]+$/.test(v)
}

export const sameTarget = (a: ErasureTarget, b: ErasureTarget): boolean =>
  a.scope === b.scope && a.kind === b.kind && a.value.trim().toLowerCase() === b.value.trim().toLowerCase()
