import type { TestsFocus } from '../../app/route'
import { toolOf } from './derive'
import { ALL_TOOLS, stackName } from './stacks'
import type { E2EReport } from './types'

/** What came while the run went, the report that is not here, and what each job said of its tests, beside one source for each tool that reported and one for all of them. */
export const LIVE = 'live'
export const REPORT = 'report'
export const UNIT = 'unit'

type Facts = {
  report: E2EReport | undefined
  unread: boolean
  over: boolean
  watched: boolean
  hasLive: boolean
  hasUnit: boolean
  more?: readonly Source[]
  focus: Pick<TestsFocus, 'tool' | 'test'>
}

type Source = { value: string; label: string }

/** The sources of the Tests tab in an order that does not change while results arrive, and the one to show: what the address asks for, else live results while the run goes, else the report, with its tools together when it has several. A run that ended keeps its live results for the reader who watched it, for an address that names them, and for a run without a report. `more` are the views that stand after them; a run that has only those also offers the missing report, and opens on it when the server can say why it is missing. */
export const sourcesOf = ({
  report,
  unread,
  over,
  watched,
  hasLive,
  hasUnit,
  more = [],
  focus,
}: Facts): { sources: Source[]; source: string | undefined; live: boolean } => {
  const runs = report?.runs ?? []
  const settled = runs.length > 0 && report?.machines === undefined
  const live = hasLive && (!over || watched || focus.tool === LIVE || !(unread || settled))
  const missing = runs.length === 0 && (live || (report !== undefined && more.length > 0))
  const explained = live || (report?.coverage.length ?? 0) > 0
  const sources = [
    ...(live ? [{ value: LIVE, label: over ? 'While it ran' : 'Live' }] : []),
    ...(runs.length > 1 ? [{ value: ALL_TOOLS, label: 'All' }] : []),
    ...runs.map((r) => ({ value: r.framework, label: stackName(r.framework) })),
    ...(missing ? [{ value: REPORT, label: 'Report' }] : []),
    ...(hasUnit ? [{ value: UNIT, label: 'By job' }] : []),
    ...more,
  ]
  const { tool, test } = focus
  const loose = tool === LIVE || tool === REPORT
  const asked = toolOf(runs, { ...(tool === undefined || loose ? {} : { tool }), ...(test ? { test } : {}) })
  const report0 = runs.length > 1 ? ALL_TOOLS : runs[0]?.framework
  const first = sources.find((s) => explained || s.value !== REPORT)?.value
  const usual = (settled || tool === REPORT) && report0 ? report0 : first
  const source = [asked, tool, usual].find((v) => sources.some((s) => s.value === v))
  return { sources, source, live }
}
