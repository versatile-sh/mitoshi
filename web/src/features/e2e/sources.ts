import type { TestsFocus } from '../../app/route'
import { frameworkLabel, toolOf } from './derive'
import type { E2EReport } from './types'

/** What came while the run went, the report that is not here, and the tests of other tools, beside one source for each framework that reported. */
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

/** The sources of the Tests tab in an order that does not change while results arrive, and the one to show: what the address asks for, else live results while the run goes, else the report. A run that ended keeps its live results for the reader who watched it, for an address that names them, and for a run without a report. `more` are the views that stand after them. */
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
  const sources = [
    ...(live ? [{ value: LIVE, label: over ? 'While it ran' : 'Live' }] : []),
    ...runs.map((r) => ({ value: r.framework as string, label: frameworkLabel[r.framework] })),
    ...(live && runs.length === 0 ? [{ value: REPORT, label: 'Report' }] : []),
    ...(hasUnit ? [{ value: UNIT, label: 'Unit' }] : []),
    ...more,
  ]
  const { tool, test } = focus
  const loose = tool === LIVE || tool === REPORT
  const asked = toolOf(runs, { ...(tool === undefined || loose ? {} : { tool }), ...(test ? { test } : {}) })
  const usual = (settled || tool === REPORT) && runs[0] ? runs[0].framework : sources[0]?.value
  const source = [asked, tool, usual].find((v) => sources.some((s) => s.value === v))
  return { sources, source, live }
}
