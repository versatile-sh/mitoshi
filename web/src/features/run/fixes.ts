import { plural } from '../../lib/format'
import type { Finding, JobView, RunView, Severity } from '../../model/types'
import { inRun } from '../context/target'
import { hintOf, isRoot, jobNames, stepOf } from '../diagnosis/derive'
import type { Failure } from '../diagnosis/types'
import { byImpact, isNews, leadOf, placeOf, plainTitle, savingShort, sentence } from './insight'
import { withFailure, withFinding, withTab, type RunRoute } from './tabs'

/** One thing to fix in a run: a failure that broke it, or a finding that asks for a change. */
export type Fix = {
  id: string
  mark: 'failed' | Severity
  title: string
  text: string
  place: string
  next: string
  saving: string | null
  to: RunRoute
  context?: string
}

/** What to fix, the best place to start first, in words what the list leaves to other tabs, and how many findings only describe the run. */
export type Fixes = { list: Fix[]; rest: string; notes: number }

const MOST_FAILURES = 5

const fileOf = (f: Failure): string => (f.file ? `${f.file}${f.line ? `:${f.line}` : ''}` : '')

const beyond = (text: string, title: string): string => {
  if (!isNews(text, title)) return ''
  return text.startsWith(title) ? sentence(text.slice(title.length).replace(/^[\s,;:.]+/, '')) : text
}

const failureFix = (f: Failure, jobs: readonly JobView[], route: RunRoute): Fix => ({
  id: f.id,
  mark: 'failed',
  title: f.title,
  text: beyond(f.message, f.title),
  place: [jobNames(f, jobs), fileOf(f) || stepOf(f, jobs)].filter(Boolean).join(' · '),
  next: hintOf(f, 'its log'),
  saving: null,
  to: withFailure(route, f.id, f.job_id),
  context: inRun({ job: f.job_id, step: f.step_number, line: f.log_line }),
})

const findingFix = (f: Finding, route: RunRoute, mark: Fix['mark'] = f.severity): Fix => ({
  id: f.id,
  mark,
  title: plainTitle(f),
  text: beyond(leadOf(f, plainTitle(f)), plainTitle(f)),
  place: placeOf(f),
  next: f.action.text,
  saving: savingShort(f),
  to: withFinding(route, f.id),
  ...(f.job_id ? { context: inRun({ job: f.job_id, step: f.step }) } : {}),
})

const notStarted = (route: RunRoute): Fix => ({
  id: 'not-started',
  mark: 'failed',
  title: 'This run did not start',
  text: 'GitHub could not start the workflow, most often because its file is not valid.',
  place: 'Whole run',
  next: '',
  saving: null,
  to: withTab(route, 'failures'),
})

const asksForChange = (f: Finding): boolean => f.severity !== 'info' || savingShort(f) !== null

const failureOf = (f: Finding): unknown => f.action.params?.['failure_id']

const isBare = (f: Failure): boolean => f.id === `job-${f.job_id}`

const moreFailures = (roots: number, followers: number): string => {
  const left = Math.max(0, roots - MOST_FAILURES)
  if (left > 0) return `${plural(left + followers, 'more failure')} in the tab Failures.`
  if (followers === 0) return ''
  return `${plural(followers, 'more failure')} only followed from ${roots === 1 ? 'this one' : 'these'}.`
}

const moreFindings = (n: number): string => {
  if (n === 0) return ''
  return n === 1
    ? '1 more insight describes the run and asks for no fix.'
    : `${n} more insights describe the run and ask for no fix.`
}

/** What to fix in a run: first what broke it, then the findings that ask for a change, the worst first. A failure that only followed another one is counted, not listed; one that only a finding knows stands for its job. */
export const fixesOf = (view: RunView, failures: readonly Failure[], route: RunRoute): Fixes => {
  const all = (view.analysis.findings ?? []).toSorted(byImpact)
  const broke = all.filter((f) => failureOf(f) && !failures.some((x) => x.id === failureOf(f)))
  const roots = failures.filter(
    (f) => isRoot(f) && f.kind !== 'cancelled' && !(isBare(f) && broke.some((b) => b.job_id === f.job_id)),
  )
  const followers = roots.length > 0 ? failures.filter((f) => !isRoot(f)).length : 0
  const others = all.filter((f) => !failureOf(f))
  const toChange = others.filter(asksForChange)
  const notes = others.length - toChange.length
  return {
    list: [
      ...(view.run.conclusion === 'startup_failure' ? [notStarted(route)] : []),
      ...broke.map((f) => findingFix(f, route, 'failed')),
      ...roots.slice(0, MOST_FAILURES).map((f) => failureFix(f, view.jobs ?? [], route)),
      ...toChange.map((f) => findingFix(f, route)),
    ],
    rest: [moreFailures(roots.length, followers), moreFindings(notes)].filter(Boolean).join(' '),
    notes,
  }
}
