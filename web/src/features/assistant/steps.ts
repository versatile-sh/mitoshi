import { isPlainRecord } from '../../lib/record'
import { kindOfTool } from '../../genui'
import type { Block, ToolStep } from './chat'
import type { ChatContext, ToolOutcome } from './protocol'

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
  list_e2e_runs: 'List runs with test results',
  get_e2e_run: 'Read the tests of a run',
  get_e2e_comparison: 'Compare tests with their base',
  get_e2e_test: 'Read one test',
  get_e2e_history: 'Read the history of a test',
  list_e2e_errors: 'List the errors of tests',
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

const RUN_URL = /\/([^/]+\/[^/]+)\/actions\/runs\/(\d+)/

const shortUrl = (url: string, said: Set<string>): string => {
  const [, repo, id] = RUN_URL.exec(url) ?? []
  if (!repo || !id) return clip(url)
  const named = said.has(repo)
  said.add(repo)
  return `${named ? '' : `${repo}, `}run id ${id}`
}

/** A few words that say what a tool call asked for, read from its input alone and without what the whole conversation is about. */
export const summarizeInput = (input: unknown, about: ChatContext | null = null): string => {
  if (!isPlainRecord(input)) return ''
  const parts: string[] = []
  const said = new Set(about === null ? [] : [about.repo])
  for (const key of SUMMARY_KEYS) {
    const v = input[key]
    if (v === about?.repo || (key === 'run_id' && v === about?.run_id)) continue
    if (typeof v === 'string' && v !== '') parts.push(key.startsWith('url') ? shortUrl(v, said) : clip(v))
    else if (typeof v === 'number')
      parts.push(key === 'number' ? `#${v}` : `${key === 'job' ? 'job' : 'run'} id ${v}`)
  }
  return parts.slice(0, 3).join(', ')
}

const ASKED_LIMIT = 600

const plain = (v: unknown): string => (typeof v === 'string' ? v : (JSON.stringify(v) ?? ''))

/** Everything a step was asked with, one `name: value` after the other; empty when it needed nothing. */
export const askedWith = (input: unknown): string => {
  if (input === undefined || input === null) return ''
  const text = isPlainRecord(input)
    ? Object.entries(input)
        .map(([name, value]) => `${name}: ${plain(value)}`)
        .join(', ')
    : plain(input)
  return text.length > ASKED_LIMIT ? `${text.slice(0, ASKED_LIMIT)}…` : text
}

export type Piece = { kind: 'text'; text: string } | { kind: 'steps'; steps: ToolStep[] }

/** The blocks of an answer with the tool calls that follow each other put into one list. */
export const piecesOf = (blocks: readonly Block[]): Piece[] => {
  const pieces: Piece[] = []
  for (const block of blocks) {
    const last = pieces.at(-1)
    if (block.kind === 'text') pieces.push(block)
    else if (last?.kind === 'steps') last.steps.push(block.step)
    else pieces.push({ kind: 'steps', steps: [block.step] })
  }
  return pieces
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
