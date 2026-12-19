import { nameOf, ownerOf } from '../../lib/repo'
import type { AppConfig, ExportsConfig } from '../../model/types'

export type GrafanaFilters = {
  repo: string
  workflows: string[]
  refs: string[]
  from: number
  to: number
}

const APP_SCHEMES: ReadonlySet<string> = new Set(['http:', 'https:'])

/** The Grafana dashboard address with the portal's filters and window as `var-*`, `from` and `to`; null when the base is not an http(s) address. */
export const grafanaUrl = (base: string | undefined, f: GrafanaFilters): string | null => {
  if (!base) return null
  let url: URL
  try {
    url = new URL(base)
  } catch {
    return null
  }
  if (!APP_SCHEMES.has(url.protocol)) return null
  url.username = ''
  url.password = ''
  const q = url.searchParams
  for (const k of ['var-org', 'var-repo', 'var-workflow', 'var-ref_class', 'from', 'to']) q.delete(k)
  q.set('var-org', ownerOf(f.repo))
  q.set('var-repo', nameOf(f.repo))
  for (const w of f.workflows) q.append('var-workflow', w)
  for (const r of f.refs) q.append('var-ref_class', r)
  q.set('from', String(Math.round(f.from)))
  q.set('to', String(Math.round(f.to)))
  return url.toString()
}

export type ExportsNotice = {
  since: number
  sinceIso: string
  observed: number | null
  grafanaUrl: string | undefined
  prometheus: boolean
  otlp: boolean
}

/** The export settings the portal can state in words, or null when exports are off or carry no usable start time. */
export const exportsNotice = (config: Pick<AppConfig, 'exports'>): ExportsNotice | null => {
  const e: ExportsConfig | undefined = config.exports
  if (!e || typeof e.since !== 'string') return null
  const since = Date.parse(e.since)
  if (!Number.isFinite(since)) return null
  return {
    since,
    sinceIso: e.since,
    observed: typeof e.observed === 'number' && Number.isFinite(e.observed) ? e.observed : null,
    grafanaUrl: typeof e.grafana_url === 'string' && e.grafana_url !== '' ? e.grafana_url : undefined,
    prometheus: e.prometheus === true,
    otlp: e.otlp === true,
  }
}

/** How many of the runs ended before the exporters began counting, so they are in the portal but not in Grafana or OTLP. */
export const runsBeforeExport = (
  runs: { created_at: string; duration_s: number; status: string }[],
  since: number,
): number =>
  runs.filter(
    (r) => r.status === 'completed' && Date.parse(r.created_at) + Math.max(0, r.duration_s) * 1000 < since,
  ).length

/** The sinks that are on, as words: "Prometheus and OTLP", "Prometheus" or "OTLP". */
export const sinksLabel = (n: Pick<ExportsNotice, 'prometheus' | 'otlp'>): string =>
  n.prometheus && n.otlp ? 'Prometheus and OTLP' : n.otlp ? 'OTLP' : 'Prometheus'
