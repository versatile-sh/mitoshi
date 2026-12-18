import { panelTypes, statMetrics, type PanelSpec, type PanelType, type StatMetric } from './types'

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

const isPanelType = (v: unknown): v is PanelType => panelTypes.some((t) => t === v)
const isMetric = (v: unknown): v is StatMetric => statMetrics.some((m) => m === v)

export const defaultPanels: PanelSpec[] = [
  { id: 'running', type: 'stat', metric: 'running', span: 3 },
  { id: 'failed', type: 'stat', metric: 'failed_24h', span: 3 },
  { id: 'success', type: 'stat', metric: 'success_rate_7d', span: 3 },
  { id: 'prs', type: 'stat', metric: 'open_prs', span: 3 },
  { id: 'repos', type: 'repos', span: 12 },
]

const clampSpan = (v: unknown): number => {
  const n = typeof v === 'number' && Number.isFinite(v) ? Math.round(v) : 12
  return Math.max(1, Math.min(12, n))
}

const readPanel = (v: unknown, index: number): PanelSpec | null => {
  if (!isRecord(v) || !isPanelType(v['type'])) return null
  const id = typeof v['id'] === 'string' && v['id'] ? v['id'] : `${v['type']}-${index}`
  const spec: PanelSpec = { id, type: v['type'], span: clampSpan(v['span']) }
  if (typeof v['repo'] === 'string' && v['repo']) spec.repo = v['repo']
  if (isMetric(v['metric'])) spec.metric = v['metric']
  return spec
}

export const readPanels = (config: unknown): PanelSpec[] => {
  const dashboard = isRecord(config) ? config['dashboard'] : null
  const raw = isRecord(dashboard) ? dashboard['panels'] : null
  if (!Array.isArray(raw)) return defaultPanels
  const panels = raw.map(readPanel).filter((p): p is PanelSpec => p !== null)
  return panels.length > 0 ? panels : defaultPanels
}
