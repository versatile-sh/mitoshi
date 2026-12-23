import { count, plural } from '../../lib/format'
import { skippedText } from '../../model/skipped'
import type { FlakyCoverage } from './types'

/** How many runs the page read, for the row of its tabs. */
export const readText = (c: FlakyCoverage): string =>
  c.pending
    ? `${count(c.runs_scanned)} of ${plural(c.runs_considered, 'run')} read`
    : `${plural(c.runs_scanned, 'run')} read`

/** Which runs the page could read, and why it could not read the others. */
export const coverageText = (c: FlakyCoverage): string =>
  [
    `${count(c.runs_with_reports)} of ${plural(c.runs_scanned, 'run')} had test results`,
    c.truncated ? 'older runs were not read' : '',
    c.runs_failed > 0 ? `${count(c.runs_failed)} could not be read` : '',
    c.skipped.length > 0 ? `reports left out: ${skippedText(c.skipped)}` : '',
    c.pending ? `${count(c.pending)} still loading` : '',
  ]
    .filter(Boolean)
    .join(', ')

const UNKNOWN = 'unknown_format'
/** The formats of a test report that this page reads. */
export const FORMATS = 'JUnit XML, TRX, Jest and Vitest JSON, TAP and libtest JSON lines'

/** What the runs have when no test of them is flaky: how many had results, how many reports were in a format that is not read, and which formats are. */
export const noneText = (c: FlakyCoverage): string => {
  const unknown = c.skipped.find((s) => s.reason === UNKNOWN)?.count ?? 0
  const others = skippedText(c.skipped.filter((s) => s.reason !== UNKNOWN))
  return [
    `${count(c.runs_with_reports)} of ${plural(c.runs_scanned, 'run')} had test results, and no commit both failed and passed a test.`,
    unknown > 0
      ? `${plural(unknown, 'more report is', 'more reports are')} in a format that this page does not read. It reads ${FORMATS}.`
      : '',
    others ? `Reports left out: ${others}.` : '',
  ]
    .filter(Boolean)
    .join(' ')
}
