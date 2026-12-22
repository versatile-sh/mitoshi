import type { RunSummary } from '../../model/types'
import type { HealthReason, HistoryWindow, RepoHistory } from '../repos/history'

export type Health = 'ok' | 'warn' | 'failing' | 'unknown'

export type SparkRun = { run_id: number; duration_s: number; conclusion: string }

/** `unread` says why a card with no run tells nothing about its repository: Mitoshi is reading it, waits for the next hour of its budget, or was refused by GitHub. */
export type RepoCardData = {
  repo: string
  provider: string
  default_branch: string
  health: Health
  running: number
  queued: number
  failed_24h: number
  runs?: number
  success_rate_7d: number | null
  p50_duration_s: number | null
  p50_trend_pct: number | null
  open_prs: number
  last_run?: RunSummary
  sparkline: SparkRun[]
  unread?: 'pending' | 'paused' | 'refused'
  reason?: HealthReason
  history?: RepoHistory
}

export type OverviewSummary = { queue_p50_s: number | null; cost_usd: number | null; runs?: number }

export type Overview = {
  repos: RepoCardData[]
  at: string
  summary?: OverviewSummary
  pending?: number
  window?: HistoryWindow
}

export const panelTypes = ['stat', 'runs', 'trend', 'repos', 'prs', 'findings'] as const
export type PanelType = (typeof panelTypes)[number]

export const statMetrics = ['running', 'failed_24h', 'success_rate_7d', 'p50_duration', 'open_prs'] as const
export type StatMetric = (typeof statMetrics)[number]

export type PanelSpec = {
  id: string
  type: PanelType
  repo?: string
  span: number
  metric?: StatMetric
}
