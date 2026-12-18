import { isPlainRecord } from '../../lib/record'

export type Json = Record<string, unknown>

export const asRecord = (v: unknown): Json => (isPlainRecord(v) ? v : {})

export const str = (v: unknown): string => (typeof v === 'string' ? v : '')

export const thresholdMeaning: Record<string, string> = {
  shard_ratio: 'A shard group is imbalanced when its slowest job runs this many times the group mean.',
  shard_min_gap_s: 'Minimum gap in seconds between the slowest job and the mean before shards are flagged.',
  timeout_ratio: 'A job is at risk when it has used this share of its timeout.',
  dominant_step_ratio: 'A step is dominant when it takes this share of its job.',
  queue_min_s: 'Total queue wait in seconds before it is reported.',
  regression_pct: 'A step regressed when it is this percent slower than its history.',
  regression_min_s: 'Minimum slowdown in seconds before a regression is reported.',
  history_runs: 'Earlier runs of the same workflow that form the baseline.',
  budget_usd: 'Runner cost of one run, in US dollars, above which a finding is raised. 0 turns it off.',
  price_per_minute:
    'Price overrides in US dollars per runner minute, by runner label or operating system family. Empty uses the GitHub list prices.',
}

const knownOrder = Object.keys(thresholdMeaning)

export type ThresholdRow = { key: string; value: string; meaning: string }

export const formatValue = (v: unknown): string => {
  if (typeof v === 'number' || typeof v === 'boolean') return String(v)
  if (typeof v === 'string') return v
  if (isPlainRecord(v))
    return Object.entries(v)
      .map(([k, x]) => `${k} ${formatValue(x)}`)
      .join(', ')
  if (Array.isArray(v)) return v.map(formatValue).join(', ')
  return '–'
}

const byKnownOrder = (a: string, b: string): number => {
  const ia = knownOrder.indexOf(a)
  const ib = knownOrder.indexOf(b)
  if (ia !== -1 && ib !== -1) return ia - ib
  if (ia !== -1) return -1
  if (ib !== -1) return 1
  return a.localeCompare(b)
}

export const readThresholds = (config: unknown): ThresholdRow[] | null => {
  const raw = asRecord(config)['thresholds']
  if (!isPlainRecord(raw)) return null
  return Object.keys(raw)
    .toSorted(byKnownOrder)
    .map((key) => ({ key, value: formatValue(raw[key]), meaning: thresholdMeaning[key] ?? '' }))
}

export type PanelRow = { id: string; type: string; span: string; target: string }

export const readPanelRows = (config: unknown): PanelRow[] | null => {
  const dashboard = asRecord(config)['dashboard']
  const panels = isPlainRecord(dashboard) ? dashboard['panels'] : null
  if (!Array.isArray(panels)) return null
  return panels.filter(isPlainRecord).map((p, i) => ({
    id: str(p['id']) || `panel-${i + 1}`,
    type: str(p['type']) || '–',
    span: typeof p['span'] === 'number' ? String(p['span']) : '–',
    target: str(p['repo']) || str(p['metric']),
  }))
}

export type FeatureRow = { name: string; enabled: boolean }

export const readFeatures = (config: unknown): FeatureRow[] | null => {
  const raw = asRecord(config)['features']
  if (!isPlainRecord(raw)) return null
  return Object.keys(raw)
    .toSorted((a, b) => a.localeCompare(b))
    .map((name) => ({ name, enabled: raw[name] === true }))
}

export const readRepos = (config: unknown): string[] | null => {
  const raw = asRecord(config)['repos']
  return Array.isArray(raw) ? raw.filter((r): r is string => typeof r === 'string') : null
}
