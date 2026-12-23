import { useMemo, type ReactNode } from 'react'
import { href } from '../../app/route'
import { useHighlighter } from '../../lib/highlight'
import { plural } from '../../lib/format'
import { isNotFound } from '../../lib/problem'
import type { RunSummary } from '../../model/types'
import { Empty, ErrorState, Note, RouteLink, SeverityBadge, Skeleton } from '../../ui'
import { useInsights } from '../insights/api'
import type { FindingGroup } from '../insights/types'
import { useRunWorkflowQuery } from '../run/workflowApi'
import { WorkflowText } from '../run/WorkflowFile'
import { jobSpots, targetsJob } from './triggers'

type Placed = { notes: Map<number, FindingGroup[]>; loose: FindingGroup[] }

/** Puts each finding on the line of the job it names; a finding whose job is not in the file stays loose. */
export const placeFindings = (text: string, groups: FindingGroup[]): Placed => {
  const spots = jobSpots(text)
  const notes = new Map<number, FindingGroup[]>()
  const loose: FindingGroup[] = []
  for (const g of groups) {
    const spot = spots.find((s) => targetsJob(g.target, s))
    if (!spot) {
      loose.push(g)
      continue
    }
    notes.set(spot.line, [...(notes.get(spot.line) ?? []), g])
  }
  return { notes, loose }
}

const Finding = ({ g }: { g: FindingGroup }) => (
  <div className="wf-finding">
    <SeverityBadge severity={g.severity} />
    <span className="wf-finding-title">{g.title}</span>
    <RouteLink
      className="goes"
      to={href({
        name: 'run',
        repo: g.worst.repo,
        id: g.worst.run_id,
        attempt: g.worst.attempt,
        tab: 'insights',
      })}
    >
      {g.runs === 1 ? 'Open its run' : `Open the worst of ${g.runs} runs`}
    </RouteLink>
  </div>
)

/** The workflow file of the latest run, with the findings of this workflow under the job they name. */
export const WorkflowFileView = ({ run, workflow }: { run: RunSummary; workflow: string }) => {
  const { data, isLoading, isError, error, refetch } = useRunWorkflowQuery({
    repo: run.repo,
    id: run.id,
    attempt: run.attempt,
  })
  const highlighter = useHighlighter()
  const insights = useInsights()
  const groups = useMemo(
    () => (insights.data?.groups ?? []).filter((g) => g.repo === run.repo && g.workflow === workflow),
    [insights.data, run.repo, workflow],
  )
  const placed = useMemo(() => placeFindings(data?.text ?? '', groups), [data, groups])
  const notes = useMemo(
    () =>
      new Map<number, ReactNode>(
        [...placed.notes].map(([line, list]) => [
          line,
          list.map((g) => <Finding key={`${g.detector}/${g.target}`} g={g} />),
        ]),
      ),
    [placed.notes],
  )
  if (isError && isNotFound(error))
    return <Empty title="No file to show">GitHub did not return the file of its last run.</Empty>
  if (isError && !data) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (isLoading || !data) return <Skeleton lines={10} />
  return (
    <>
      {placed.loose.length > 0 ? (
        <Note
          icon="info"
          action={
            <RouteLink className="goes" to={href({ name: 'repo', repo: run.repo, tab: 'insights' })}>
              Open Insights
            </RouteLink>
          }
        >
          {plural(placed.loose.length, 'more finding')} without a line in this file.
        </Note>
      ) : null}
      <WorkflowText file={data} highlighter={highlighter} notes={notes} />
      {data.truncated ? (
        <Note icon="alert" tone="warn">
          The file is longer than this page shows. The rest of it is on GitHub.
        </Note>
      ) : null}
    </>
  )
}
