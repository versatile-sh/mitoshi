import { isPlainRecord } from '../../lib/record'
import { asRecord, str } from '../../model/read'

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
