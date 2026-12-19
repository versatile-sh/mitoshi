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

/** What the saturation panel says about runners online: the count read, or why none was. */
export const runnersLine = (report: QueueReport): string => {
  const online = report.saturation.runners_online
  if (online !== null) {
    const gap =
      report.runners.unavailable > 0
        ? ` The list could not be read for ${report.runners.unavailable} repositories.`
        : ''
    return `${online} self-hosted ${online === 1 ? 'runner' : 'runners'} online.${gap}`
  }
  return `Runners online are not shown: ${report.runners.reason ?? 'no runner list could be read'}.`
}

/** The busy and online self-hosted runners of a series as "3 of 5 busy", or null when no inventory was read for it. */
export const headcount = (s: { runners_online: number | null; runners_busy: number | null }): string | null =>
  s.runners_online === null ? null : `${s.runners_busy ?? 0} of ${s.runners_online} busy`
