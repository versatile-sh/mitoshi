import { createElement, lazy, type ComponentType, type LazyExoticComponent, type ReactNode } from 'react'
import { bring } from '../lib/bring'
import { isE2EErrorsResult } from './e2eErrorsGuard'
import {
  isAnalysisResult,
  isCompareResult,
  isDiagnosisResult,
  isE2EHistoryResult,
  isE2ERunResult,
  isE2ERunsResult,
  isE2ETestResult,
  isFindingResult,
  isFixPromptResult,
  isInsightResult,
  isLogHitsResult,
  isPrChecksResult,
  isRunSummaryResult,
  isTrendSeriesResult,
} from './guards'
import { isE2EComparisonResult } from './comparisonGuard'

export type ResultKind = {
  accepts: (data: unknown) => boolean
  render: (data: unknown) => ReactNode
}

type ViewProps<T> = { data: T }

const kind = <T>(
  guard: (v: unknown) => v is T,
  load: () => Promise<{ default: ComponentType<ViewProps<T>> }>,
): ResultKind => {
  const View: LazyExoticComponent<ComponentType<ViewProps<T>>> = lazy(() => bring(load))
  return {
    accepts: guard,
    render: (data) => (guard(data) ? createElement(View, { data }) : null),
  }
}

const from =
  <M extends Record<string, unknown>>(load: () => Promise<M>) =>
  <K extends keyof M>(name: K) =>
  () =>
    load().then((m) => ({ default: m[name] }))

const view = from(() => import('./views'))
const e2eView = from(() => import('./e2eViews'))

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
  e2e_runs: kind(isE2ERunsResult, e2eView('E2ERunsView')),
  e2e_run: kind(isE2ERunResult, e2eView('E2ERunView')),
  e2e_comparison: kind(isE2EComparisonResult, from(() => import('./comparisonView'))('E2EComparisonView')),
  e2e_test: kind(isE2ETestResult, e2eView('E2ETestView')),
  e2e_history: kind(isE2EHistoryResult, e2eView('E2EHistoryView')),
  e2e_errors: kind(isE2EErrorsResult, from(() => import('./e2eErrorsView'))('E2EErrorsView')),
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
  list_e2e_runs: 'e2e_runs',
  get_e2e_run: 'e2e_run',
  get_e2e_comparison: 'e2e_comparison',
  get_e2e_test: 'e2e_test',
  get_e2e_history: 'e2e_history',
  list_e2e_errors: 'e2e_errors',
}

export const kindOfTool = (tool: string): ResultKindName | null =>
  Object.hasOwn(toolKinds, tool) ? (toolKinds[tool] ?? null) : null

export type Resolved = { status: 'ok'; node: ReactNode } | { status: 'unknown-kind' } | { status: 'invalid' }

export const resolveResult = (name: string, data: unknown): Resolved => {
  if (!isResultKind(name)) return { status: 'unknown-kind' }
  const entry: ResultKind = registry[name]
  return entry.accepts(data) ? { status: 'ok', node: entry.render(data) } : { status: 'invalid' }
}
