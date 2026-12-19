import type { Tone } from '../../ui'
import type { QueueKind, QueueReport } from '../../model/types'

export const WAIT_WARN_S = 60
export const WAIT_DANGER_S = 300

const KIND_LABELS: Record<QueueKind, string> = {
  'github-hosted': 'GitHub-hosted',
  larger: 'Larger',
  'self-hosted': 'Self-hosted',
  arc: 'ARC scale set',
}

export const kindLabel = (kind: QueueKind): string => KIND_LABELS[kind]

export const waitTone = (p95: number): Tone =>
  p95 >= WAIT_DANGER_S ? 'danger' : p95 >= WAIT_WARN_S ? 'warn' : 'ok'

/** The labels whose p95 wait is worth acting on, slowest first. */
export const saturated = (report: QueueReport): string[] =>
  report.labels.filter((g) => g.wait_p95_s >= WAIT_WARN_S).map((g) => g.label)

export const skippedLine = (skipped: QueueReport['skipped']): string => {
  const parts = [
    skipped.unstarted > 0 ? `${skipped.unstarted} never started` : '',
    skipped.invalid > 0 ? `${skipped.invalid} with unusable timestamps` : '',
  ].filter(Boolean)
  return parts.length === 0 ? '' : `Left out of the percentiles: ${parts.join(', ')}.`
}
