import { isPlainRecord } from '../../lib/record'
import { isTrendPoints } from '../../model/guards'
import { readFindings } from '../insights/types'
import type { ResultKindName } from '../../genui'

export type Adapted = { kind: ResultKindName; data: unknown }

const count = (v: unknown, fallback: number): number =>
  typeof v === 'number' && Number.isFinite(v) ? v : fallback

const runOf = (query: Record<string, string>): { repo: string; id: number; attempt: number } => ({
  repo: query['repo'] ?? '',
  id: Number(query['id']),
  attempt: Number(query['attempt'] ?? 0) || 0,
})

/** Maps the REST body a `ref` points at to the payload of the result kind its tool renders as; null when the tool has no view for it. */
export const adaptRef = (tool: string, body: unknown, query: Record<string, string>): Adapted | null => {
  switch (tool) {
    case 'list_runs':
      return Array.isArray(body) ? { kind: 'run_summary', data: { runs: body } } : null
    case 'get_trend':
      return isTrendPoints(body)
        ? {
            kind: 'trend_series',
            data: { label: `${query['repo'] ?? ''} run duration (s)`, values: body.map((p) => p.duration_s) },
          }
        : null
    case 'get_insights': {
      const report = readFindings(body)
      return { kind: 'insight', data: { groups: report.groups, analysed: report.coverage.runs_analysed } }
    }
    case 'search_logs': {
      if (!isPlainRecord(body) || !Array.isArray(body['lines'])) return null
      return {
        kind: 'log_hits',
        data: { lines: body['lines'], total: count(body['total'], body['lines'].length) },
      }
    }
    case 'get_pr':
      return isPlainRecord(body) ? { kind: 'pr_checks', data: body } : null
    case 'get_diagnosis':
      return isPlainRecord(body)
        ? { kind: 'diagnosis', data: { run: runOf(query), failures: body['failures'] ?? [] } }
        : null
    case 'analyze_run':
      return isPlainRecord(body)
        ? { kind: 'analysis', data: { ...body, findings: body['findings'] ?? [] } }
        : null
    case 'get_findings':
      return isPlainRecord(body) ? { kind: 'finding', data: { findings: body['findings'] ?? [] } } : null
    default:
      return null
  }
}
