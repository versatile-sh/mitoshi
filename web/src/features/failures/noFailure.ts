import { plural } from '../../lib/format'
import { ratesOver } from '../../lib/rates'
import type { RunSummary } from '../../model/types'

/** What a page of failures says when no run of the range failed: how many passed, or why none could count. `where` names the repositories it reads. */
export const noFailureOf = (runs: RunSummary[], where: string): { title: string; why: string } => {
  const { of } = ratesOver(runs)
  if (of > 0)
    return { title: 'No failed runs', why: `${plural(of, 'run')} passed in the range, and none failed.` }
  return runs.some((r) => r.status === 'completed')
    ? {
        title: 'No run passed or failed in this range',
        why: 'Every finished run was cancelled or skipped, and those do not count.',
      }
    : {
        title: 'No finished run in this range',
        why: `Failures are read from the runs of ${where} that finished.`,
      }
}
