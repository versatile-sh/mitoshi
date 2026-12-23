import { boardOf, MAX_PANES, type Node, type Pane, type Share } from '../../lib/board'
import type { PanelSpec, PanelType, StatMetric } from '../overview/types'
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

const ofType: Record<Exclude<PanelType, 'stat'>, PanelId> = {
  runs: 'recent-runs',
  trend: 'duration-trend',
  repos: 'repos',
  prs: 'open-prs',
  findings: 'insights',
}

const shareOf = ({ id, type, repo, span, metric }: PanelSpec): Share => ({
  id,
  panel: type === 'stat' ? ofMetric[metric ?? 'success_rate_7d'] : ofType[type],
  span,
  ...(repo ? { repo } : {}),
})

/** The board that an operator laid out under `dashboard.panels`, of as many panels as a board holds, or null without one. */
export const operatorBoard = (specs: readonly PanelSpec[]): Node | null =>
  boardOf([...new Map(specs.map((s) => [s.id, shareOf(s)])).values()].slice(0, MAX_PANES), isFigure)
