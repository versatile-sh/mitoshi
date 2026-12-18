import { str } from '../settings/read'
import { isPlainRecord } from '../../lib/record'

export type LicenseCount = { license: string; count: number }

export type Compliance = {
  version: string
  commit: string
  dirty: boolean
  goVersion: string
  provenance: { status: 'declared' | 'not_declared'; ref: string; note: string }
  sbom: {
    embedded: boolean
    format: string
    components: number
    unlicensed: number
    licenses: LicenseCount[]
    note: string
  }
  dependencies: {
    licensesAllowed: string[]
    copyleft: string
    preference: string
    modules: number
    direct: { path: string; version: string }[]
  }
  links: { label: string; url: string }[]
}

const int = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

const strings = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : []

const safeUrl = (u: string): boolean => u.startsWith('https://')

/** Reads GET /api/admin/compliance; null when the body is not that document. */
export const readCompliance = (body: unknown): Compliance | null => {
  if (!isPlainRecord(body) || typeof body['version'] !== 'string') return null
  const p = isPlainRecord(body['provenance']) ? body['provenance'] : {}
  const s = isPlainRecord(body['sbom']) ? body['sbom'] : {}
  const d = isPlainRecord(body['dependencies']) ? body['dependencies'] : {}
  return {
    version: body['version'],
    commit: str(body['commit']),
    dirty: body['dirty'] === true,
    goVersion: str(body['go_version']),
    provenance: {
      status: p['status'] === 'declared' ? 'declared' : 'not_declared',
      ref: str(p['ref']),
      note: str(p['note']),
    },
    sbom: {
      embedded: s['embedded'] === true,
      format: str(s['format']),
      components: int(s['components']),
      unlicensed: int(s['unlicensed']),
      licenses: Array.isArray(s['licenses'])
        ? s['licenses']
            .filter(isPlainRecord)
            .map((l) => ({ license: str(l['license']), count: int(l['count']) }))
        : [],
      note: str(s['note']),
    },
    dependencies: {
      licensesAllowed: strings(d['licenses_allowed']),
      copyleft: str(d['copyleft']),
      preference: str(d['preference']),
      modules: int(d['modules']),
      direct: Array.isArray(d['direct'])
        ? d['direct'].filter(isPlainRecord).map((m) => ({ path: str(m['path']), version: str(m['version']) }))
        : [],
    },
    links: Array.isArray(body['links'])
      ? body['links']
          .filter(isPlainRecord)
          .map((l) => ({ label: str(l['label']), url: str(l['url']) }))
          .filter((l) => l.label !== '' && safeUrl(l.url))
      : [],
  }
}

/** A short commit id, or a dash when the build carries none. */
export const shortCommit = (c: string): string => (c ? c.slice(0, 12) : '–')

/** "MIT 12, Apache-2.0 3 and 1 without a licence" for the licence summary line. */
export const licenseSummary = (s: Compliance['sbom']): string => {
  const parts = s.licenses.slice(0, 5).map((l) => `${l.license} ${l.count}`)
  if (s.unlicensed > 0) parts.push(`${s.unlicensed} without a licence`)
  return parts.join(', ')
}
