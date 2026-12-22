import { isPlainRecord } from '../../lib/record'
import { kindOfTool } from '../../genui'
import type { ToolOutcome } from './protocol'

const labels: Readonly<Record<string, string>> = {
  list_runs: 'List runs',
  get_run: 'Read a run',
  analyze_run: 'Analyse a run',
  get_fix_prompt: 'Prepare a fix prompt',
  get_findings: 'Read findings',
  compare_runs: 'Compare runs',
  get_diagnosis: 'Diagnose a failure',
  get_insights: 'Read insights',
  get_trend: 'Read a trend',
  search_logs: 'Search logs',
  get_pr: 'Read a pull request',
  list_e2e_runs: 'List browser test runs',
  get_e2e_run: 'Read the browser tests of a run',
  get_e2e_comparison: 'Compare browser tests with their base',
  get_e2e_test: 'Read one browser test',
  get_e2e_history: 'Read the history of a test',
  list_e2e_errors: 'List the errors of browser tests',
  get_e2e_machines: 'Compare numbers of machines',
  get_e2e_replay: 'Read the replay of a test',
  get_interface_coverage: 'Read which controls the tests used',
  get_accessibility_problems: 'Read the accessibility problems of a run',
  list_interface_coverage: 'Compare interfaces over time',
}

export const toolLabel = (tool: string): string =>
  Object.hasOwn(labels, tool) ? (labels[tool] ?? tool) : tool

const SUMMARY_KEYS = [
  'repo',
  'url',
  'url_a',
  'url_b',
  'query',
  'workflow',
  'branch',
  'job',
  'number',
  'run_id',
] as const

const MAX_PART = 40

const clip = (s: string): string => (s.length > MAX_PART ? `${s.slice(0, MAX_PART - 1)}…` : s)

const shortUrl = (url: string): string => {
  const m = /\/([^/]+\/[^/]+)\/actions\/runs\/(\d+)/.exec(url)
  return m?.[1] && m[2] ? `${m[1]} #${m[2]}` : clip(url)
}

/** A few words that say what a tool call asked for, read from its input alone. */
export const summarizeInput = (input: unknown): string => {
  if (!isPlainRecord(input)) return ''
  const parts: string[] = []
  for (const key of SUMMARY_KEYS) {
    const v = input[key]
    if (typeof v === 'string' && v !== '') parts.push(key.startsWith('url') ? shortUrl(v) : clip(v))
    else if (typeof v === 'number') parts.push(`#${v}`)
  }
  return parts.slice(0, 3).join(' · ')
}

export type StepLook = 'running' | 'done' | 'failed' | 'idle'

/** How a step looks in its header: running while it has no result and a turn is live. */
export const stepLook = (outcome: ToolOutcome | null, live: boolean): StepLook => {
  if (outcome === null) return live ? 'running' : 'idle'
  return outcome.status === 'error' ? 'failed' : 'done'
}

export const omittedNote = (tool: string): string =>
  tool === 'get_fix_prompt'
    ? 'The prompt is too long to stream here. Open the run and use Results for AI.'
    : 'This result was too large to show here.'

/** The result kind to render with: the one the server named, else the one the tool maps to, else none. */
export const resultKind = (tool: string, named: string | null): string | null => named ?? kindOfTool(tool)
