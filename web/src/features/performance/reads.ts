import { plural } from '../../lib/format'
import { asRecord, num, str } from '../../model/read'

/** How much of what a page needs GitHub has given so far, counted in repositories. */
export type Reads = {
  repositories: number
  read: number
  pending: number
  unavailable: number
  skipped: number
  reason: string
}

/** The runs whose jobs were read, out of those of the window. */
export type Sampled = {
  considered: number
  analysed: number
  failed: number
  truncated: boolean
  pending: number
}

export const readReads = (v: unknown): Reads => {
  const r = asRecord(v)
  return {
    repositories: num(r.repositories),
    read: num(r.read),
    pending: num(r.pending),
    unavailable: num(r.unavailable),
    skipped: num(r.skipped),
    reason: str(r.reason),
  }
}

export const readSampled = (v: unknown): Sampled => {
  const r = asRecord(v)
  return {
    considered: num(r.runs_considered),
    analysed: num(r.runs_analysed),
    failed: num(r.runs_failed),
    truncated: r.truncated === true,
    pending: num(r.pending),
  }
}

const repositories = (n: number): string => plural(n, 'repository', 'repositories')

/** What is missing from the history a page was counted from, in plain sentences; empty when every repository was read. */
export const readsLine = (r: Reads): string => {
  const parts: string[] = []
  if (r.pending > 0) parts.push(`${repositories(r.pending)} still loading.`)
  if (r.unavailable > 0)
    parts.push(
      `${repositories(r.unavailable)} could not be read${r.reason ? `: ${r.reason.replace(/\.$/, '')}` : ''}.`,
    )
  if (r.skipped > 0) parts.push(`${repositories(r.skipped)} past the limit of one page were left out.`)
  return parts.join(' ')
}

/** How many runs the times and the prices were read from, in one sentence; empty when no run was found. */
export const sampledLine = (s: Sampled): string => {
  if (s.considered === 0) return ''
  const loading = s.pending > 0 ? `, ${s.pending} still loading` : ''
  const failed = s.failed > 0 ? `, ${s.failed} could not be read` : ''
  return s.analysed >= s.considered
    ? `The jobs of all ${s.considered} runs were read${loading}${failed}.`
    : `The jobs of ${s.analysed} of ${s.considered} runs were read${loading}${failed}; the others count as the runs of their workflow that were read.`
}

/** The time before which some runs of the window are not known, as a sentence, or an empty string. */
export const partialLine = (before: string | null, at: (iso: string) => string): string =>
  before ? `Runs before ${at(before)} are not all known, so the window starts there for the comparison.` : ''

/** Takes an answer that holds nothing yet, because GitHub has not given it, for one that is still on its way, so that a page never says "none" before it knows. */
export const untilRead = <T, R extends { data?: T | undefined; isLoading: boolean }>(
  result: R,
  blank: (data: T) => boolean,
): R =>
  result.data !== undefined && blank(result.data) ? { ...result, data: undefined, isLoading: true } : result
