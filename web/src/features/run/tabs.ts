import type { JobPane, LogFocus, Route, RunFocus, RunTab } from '../../app/route'

export type { RunTab } from '../../app/route'

/** The tab names of a run page; none may reuse the name of a page that lists runs. */
export const runTabLabel: Record<RunTab, string> = {
  summary: 'Summary',
  canvas: 'Canvas',
  graph: 'Timeline',
  jobs: 'Jobs',
  insights: 'Insights',
  failures: 'Failures',
  tests: 'Tests',
  shards: 'Split jobs',
  compare: 'Compare',
  workflow: 'Workflow file',
  artifacts: 'Artifacts',
}

/** The name of the tab that shows the jobs of a run in order, as a canvas or on a timeline. */
export const pipelineLabel = 'Pipeline'

export type PipelineView = Extract<RunTab, 'canvas' | 'graph'>

export const isPipelineView = (tab: string | null | undefined): tab is PipelineView =>
  tab === 'canvas' || tab === 'graph'

export type RunRoute = Extract<Route, { name: 'run' }>

type RunId = Pick<RunRoute, 'repo' | 'id' | 'attempt'>

type Parts = {
  tab?: RunTab | undefined
  job?: number | undefined
  pane?: JobPane | undefined
  explicit?: boolean
}

const hasFocus = (f: RunFocus): boolean => Boolean(f.step || f.line)

/** The tab a run route opens: an explicit tab first, when the run has it, then the job a link names, then the failures of a finished failed run, else the summary. */
export const resolveTab = (r: RunFocus, hasShards: boolean, failed = false, hasFile = true): RunTab => {
  if (r.tab === 'shards' && !hasShards) return 'summary'
  if (r.tab === 'workflow' && !hasFile) return 'jobs'
  if (r.tab) return r.tab
  if (r.job) return 'jobs'
  return failed ? 'failures' : 'summary'
}

const build = (r: RunId, p: Parts): RunRoute => ({
  name: 'run',
  repo: r.repo,
  id: r.id,
  attempt: r.attempt,
  ...(p.tab && (p.tab !== 'summary' || p.job !== undefined || p.explicit) ? { tab: p.tab } : {}),
  ...(p.job === undefined ? {} : { job: p.job }),
  ...(p.pane && p.pane !== 'steps' ? { pane: p.pane } : {}),
})

const groupsOf = (r: RunRoute): Pick<RunRoute, 'open' | 'shut'> =>
  r.tab === 'insights' || r.tab === 'failures'
    ? {}
    : {
        ...(r.open ? { open: r.open } : {}),
        ...(r.shut ? { shut: r.shut } : {}),
      }

/** Switches the tab and keeps the selected job; a log position or pane belongs to one tab and is dropped. Opening the Jobs tab pins the job on screen so a live run cannot swap it. A run that opens on its failures by default writes the summary explicitly. */
export const withTab = (r: RunRoute, tab: RunTab, onScreen?: number, opensOnFailures = false): RunRoute =>
  build(r, { tab, job: r.job ?? (tab === 'jobs' ? onScreen : undefined), explicit: opensOnFailures })

/** Switches the tab and leaves the picked job behind: where an open job lies over its list, only a tap opens one. */
export const withTabAlone = (r: RunRoute, tab: RunTab, opensOnFailures = false): RunRoute =>
  build(r, { tab, explicit: opensOnFailures })

/** Opens a job on the Jobs tab, on its steps unless the caller keeps the pane the reader was on; the matrix groups the reader opened or shut stay as they were. */
export const withJob = (r: RunRoute, job: number, pane?: JobPane): RunRoute => ({
  ...build(r, { tab: 'jobs', job, pane }),
  ...groupsOf(r),
})

/** The list of jobs with none of them open. */
export const withoutJob = (r: RunRoute): RunRoute => ({ ...build(r, { tab: 'jobs' }), ...groupsOf(r) })

/** Picks a job on the canvas or the timeline, and a step of it, or clears the pick with no job; the pane is the one the reader was on, and the matrix groups stay as they were. */
export const withPipelineJob = (
  r: RunRoute,
  job: number | undefined,
  step?: number,
  pane?: JobPane,
): RunRoute => ({
  ...build(r, {
    tab: isPipelineView(r.tab) ? r.tab : 'canvas',
    job,
    pane: job === undefined || step !== undefined ? undefined : pane,
  }),
  ...(job === undefined || step === undefined ? {} : { step }),
  ...groupsOf(r),
})

/** Opens one finding beside the list of the Insights tab, or closes it with no id; the selected job stays for the other tabs. */
export const withFinding = (r: RunRoute, id?: string): RunRoute => ({
  ...build(r, { tab: 'insights', job: r.job }),
  ...(id === undefined ? {} : { open: [id] }),
})

/** Opens one failure beside the list of the Failures tab; `job` is the one whose log is on screen, which the other tabs keep. With the `logs` pane a small screen shows that log alone. */
export const withFailure = (r: RunRoute, id: string, job: number, pane?: JobPane): RunRoute => ({
  ...build(r, { tab: 'failures', job, pane }),
  open: [id],
})

/** The list of failures with none of them picked. */
export const withoutFailure = (r: RunRoute): RunRoute => build(r, { tab: 'failures' })

/** Shows the steps, the log, the findings or the tests of a job in the tab its panel is open in; `at` is the place in the log. The job becomes explicit in the URL. */
export const withPane = (
  r: RunRoute,
  job: number,
  pane: JobPane,
  at: Pick<LogFocus, 'step' | 'line'> = {},
): RunRoute => ({
  ...build(r, { tab: isPipelineView(r.tab) ? r.tab : 'jobs', job, pane }),
  ...(at.step === undefined ? {} : { step: at.step }),
  ...(at.line === undefined ? {} : { line: at.line }),
  ...groupsOf(r),
})

/** The pane a reader sees for a job: the chosen one, else the logs when the link points inside the log. */
export const paneOf = (r: RunFocus, job: number | undefined): JobPane =>
  r.pane ?? (job !== undefined && r.job === job && hasFocus(r) ? 'logs' : 'steps')
