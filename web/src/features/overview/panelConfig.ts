import { panelTypes, statMetrics, type PanelSpec, type PanelType, type StatMetric } from './types'
import { isRecord } from '../../lib/record'

const isPanelType = (v: unknown): v is PanelType => panelTypes.some((t) => t === v)
const isMetric = (v: unknown): v is StatMetric => statMetrics.some((m) => m === v)

/** What a configuration without panels reads as. */
export const noPanels: readonly PanelSpec[] = []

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

/** The panels an operator wrote under `dashboard.panels`, without the ones that cannot be read. */
export const readPanels = (config: unknown): readonly PanelSpec[] => {
  const dashboard = isRecord(config) ? config['dashboard'] : null
  const raw = isRecord(dashboard) ? dashboard['panels'] : null
  if (!Array.isArray(raw)) return noPanels
  const panels = raw.map(readPanel).filter((p): p is PanelSpec => p !== null)
  return panels.length > 0 ? panels : noPanels
}
