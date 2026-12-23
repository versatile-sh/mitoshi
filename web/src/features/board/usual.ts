import { boardOf, readBoard, type Node, type Pane, type Share } from '../../lib/board'
import { own } from '../../lib/own'
import type { PanelSpec, StatMetric } from '../overview/types'
import type { PanelId } from './catalog'
import { isFigure } from './known'

const pane = (panel: PanelId, size: number): Pane => ({ id: panel, panel, size })

/** The board of somebody who has none and whose operator set none up: how the fleet does in three figures, what fails now, and what is slow or waits. */
export const usualBoard: Node = {
  dir: 'column',
  size: 1,
  parts: [
    {
      dir: 'row',
      size: 0.16,
      parts: [pane('failure-rate', 1 / 3), pane('wait', 1 / 3), pane('cost', 1 / 3)],
    },
    {
      dir: 'row',
      size: 0.84,
      parts: [
        pane('attention', 0.5),
        { dir: 'column', size: 0.5, parts: [pane('slowest', 0.5), pane('open-prs', 0.5)] },
      ],
    },
  ],
}

const ofMetric: Record<StatMetric, PanelId> = {
  running: 'in-flight',
  failed_24h: 'failed-today',
  success_rate_7d: 'success-week',
  p50_duration: 'duration',
  open_prs: 'pr-count',
}

const firstNames: Readonly<Record<string, PanelId>> = {
  runs: 'recent-runs',
  trend: 'duration-trend',
  prs: 'open-prs',
  findings: 'insights',
}

/** The panel that a `type` of the configuration means; six of them have a name from before the gallery. */
export const panelOfType = (type: string, metric: StatMetric = 'success_rate_7d'): string =>
  type === 'stat' ? ofMetric[metric] : (own(firstNames, type) ?? type)

const shareOf = (s: PanelSpec): Share => {
  if (s.stack) return { ...s, stack: s.stack.map(shareOf) }
  const { type, metric, ...place } = s
  return { ...place, panel: panelOfType(type, metric) }
}

/** The board that an operator laid out under `dashboard.panels`, of as many panels as a board holds, or null without one. */
export const operatorBoard = (specs: readonly PanelSpec[]): Node | null =>
  readBoard(boardOf(specs.map(shareOf), isFigure))
