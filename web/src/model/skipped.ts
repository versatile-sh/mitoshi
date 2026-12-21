import { own } from '../lib/own'
import { list, num, str } from './read'

/** Test report artifacts that a scan left out, counted by reason. */
export type SkippedReports = { reason: string; count: number }

const words: Record<string, string> = {
  too_large: 'too large',
  too_many_entries: 'with too many files',
  too_many_artifacts: 'past the artifact limit of a run',
  expired: 'expired',
  unknown_format: 'in an unknown format',
  failed: 'unreadable',
}

/** Keeps the valid entries of `coverage.skipped`; an older server sends none. */
export const readSkipped = (v: unknown): SkippedReports[] =>
  list(v)
    .map((s) => ({ reason: str(s['reason']), count: num(s['count']) }))
    .filter((s) => s.count > 0)

/** The reports a scan left out and why, such as `2 too large, 1 expired`; empty when it read every one. */
export const skippedText = (skipped: readonly SkippedReports[]): string =>
  skipped.map((s) => `${s.count} ${own(words, s.reason) ?? 'not usable'}`).join(', ')
