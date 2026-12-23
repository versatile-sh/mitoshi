import { statMetrics, type PanelSpec, type StatMetric } from './types'
import { isPanel } from '../../lib/board'
import { isRecord } from '../../lib/record'

const isMetric = (v: unknown): v is StatMetric => statMetrics.some((m) => m === v)

/** What a configuration without panels reads as. */
export const noPanels: readonly PanelSpec[] = []

const within = (v: unknown, most: number): number | undefined =>
  typeof v === 'number' && Number.isFinite(v) ? Math.max(1, Math.min(most, Math.round(v))) : undefined

const readPanel = (v: unknown, place: string): PanelSpec[] => {
  if (!isRecord(v)) return []
  const height = within(v['height'], 100)
  const size = { span: within(v['span'], 12) ?? 12, ...(height === undefined ? {} : { height }) }
  if (Array.isArray(v['stack'])) {
    const stack = v['stack'].flatMap((p, i) => readPanel(p, `${place}-${i}`))
    return stack.length > 0 ? [{ ...size, stack }] : []
  }
  const { type, id, repo, metric } = v
  if (!isPanel(type)) return []
  return [
    {
      ...size,
      id: typeof id === 'string' && id ? id : `${type.replace(':', '-')}-${place}`,
      type,
      ...(typeof repo === 'string' && repo ? { repo } : v['hidden'] === true ? { hidden: true } : {}),
      ...(isMetric(metric) ? { metric } : {}),
    },
  ]
}

/** The panels an operator wrote under `dashboard.panels`, without the ones that cannot be read. */
export const readPanels = (config: unknown): readonly PanelSpec[] => {
  const dashboard = isRecord(config) ? config['dashboard'] : null
  const raw = isRecord(dashboard) ? dashboard['panels'] : null
  if (!Array.isArray(raw)) return noPanels
  const panels = raw.flatMap((p, i) => readPanel(p, String(i)))
  return panels.length > 0 ? panels : noPanels
}
