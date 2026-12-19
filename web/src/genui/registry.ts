import { createElement, lazy, type ComponentType, type LazyExoticComponent, type ReactNode } from 'react'
import {
  isAnalysisResult,
  isCompareResult,
  isDiagnosisResult,
  isFindingResult,
  isFixPromptResult,
  isInsightResult,
  isLogHitsResult,
  isPrChecksResult,
  isRunSummaryResult,
  isTrendSeriesResult,
} from './guards'
import type * as Views from './views'

export type ResultKind = {
  accepts: (data: unknown) => boolean
  render: (data: unknown) => ReactNode
}

type ViewProps<T> = { data: T }

const kind = <T>(
  guard: (v: unknown) => v is T,
  load: () => Promise<{ default: ComponentType<ViewProps<T>> }>,
): ResultKind => {
  const View: LazyExoticComponent<ComponentType<ViewProps<T>>> = lazy(load)
  return {
    accepts: guard,
    render: (data) => (guard(data) ? createElement(View, { data }) : null),
  }
}

const views = () => import('./views')
const view =
  <K extends keyof typeof Views>(name: K) =>
  () =>
    views().then((m) => ({ default: m[name] }))

/** Result kinds the portal can render, each with the guard that vets its payload. */
export const registry = {
  insight: kind(isInsightResult, view('InsightView')),
  finding: kind(isFindingResult, view('FindingView')),
  diagnosis: kind(isDiagnosisResult, view('DiagnosisView')),
  run_summary: kind(isRunSummaryResult, view('RunSummaryView')),
  trend_series: kind(isTrendSeriesResult, view('TrendSeriesView')),
  analysis: kind(isAnalysisResult, view('AnalysisView')),
  compare: kind(isCompareResult, view('CompareView')),
  fix_prompt: kind(isFixPromptResult, view('FixPromptView')),
  log_hits: kind(isLogHitsResult, view('LogHitsView')),
  pr_checks: kind(isPrChecksResult, view('PrChecksView')),
} as const satisfies Record<string, ResultKind>

export type ResultKindName = keyof typeof registry

export const isResultKind = (name: string): name is ResultKindName => Object.hasOwn(registry, name)

/** Tool name to result kind: the tools of the MCP registry. */
export const toolKinds: Readonly<Record<string, ResultKindName>> = {
  get_findings: 'finding',
  list_runs: 'run_summary',
  get_diagnosis: 'diagnosis',
  get_insights: 'insight',
  get_trend: 'trend_series',
  analyze_run: 'analysis',
  compare_runs: 'compare',
  get_fix_prompt: 'fix_prompt',
  search_logs: 'log_hits',
  get_pr: 'pr_checks',
}

export const kindOfTool = (tool: string): ResultKindName | null =>
  Object.hasOwn(toolKinds, tool) ? (toolKinds[tool] ?? null) : null

export type Resolved = { status: 'ok'; node: ReactNode } | { status: 'unknown-kind' } | { status: 'invalid' }

export const resolveResult = (name: string, data: unknown): Resolved => {
  if (!isResultKind(name)) return { status: 'unknown-kind' }
  const entry: ResultKind = registry[name]
  return entry.accepts(data) ? { status: 'ok', node: entry.render(data) } : { status: 'invalid' }
}
