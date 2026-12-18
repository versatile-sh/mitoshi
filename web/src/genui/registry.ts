import { createElement, type ComponentType, type ReactNode } from 'react'
import {
  isDiagnosisResult,
  isFindingResult,
  isInsightResult,
  isRunSummaryResult,
  isTrendSeriesResult,
} from './guards'
import { DiagnosisView, FindingView, InsightView, RunSummaryView, TrendSeriesView } from './views'

export type ResultKind = {
  accepts: (data: unknown) => boolean
  render: (data: unknown) => ReactNode
}

const kind = <T>(guard: (v: unknown) => v is T, View: ComponentType<{ data: T }>): ResultKind => ({
  accepts: guard,
  render: (data) => (guard(data) ? createElement(View, { data }) : null),
})

/** Result kinds the portal can render, each with the guard that vets its payload. */
export const registry = {
  insight: kind(isInsightResult, InsightView),
  finding: kind(isFindingResult, FindingView),
  diagnosis: kind(isDiagnosisResult, DiagnosisView),
  run_summary: kind(isRunSummaryResult, RunSummaryView),
  trend_series: kind(isTrendSeriesResult, TrendSeriesView),
} as const satisfies Record<string, ResultKind>

export type ResultKindName = keyof typeof registry

export const isResultKind = (name: string): name is ResultKindName => Object.hasOwn(registry, name)

/** Tool name to result kind: the MCP tools of `mitoshi mcp` and the portal's own diagnosis call. */
export const toolKinds: Readonly<Record<string, ResultKindName>> = {
  get_findings: 'finding',
  list_runs: 'run_summary',
  run_diagnosis: 'diagnosis',
  get_insights: 'insight',
  get_trend: 'trend_series',
}

export const kindOfTool = (tool: string): ResultKindName | null =>
  Object.hasOwn(toolKinds, tool) ? (toolKinds[tool] ?? null) : null

export type Resolved = { status: 'ok'; node: ReactNode } | { status: 'unknown-kind' } | { status: 'invalid' }

export const resolveResult = (name: string, data: unknown): Resolved => {
  if (!isResultKind(name)) return { status: 'unknown-kind' }
  const entry: ResultKind = registry[name]
  return entry.accepts(data) ? { status: 'ok', node: entry.render(data) } : { status: 'invalid' }
}
