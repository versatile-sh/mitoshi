import { useMemo, type ReactNode } from 'react'
import { href } from '../../app/route'
import { shortSha } from '../../lib/format'
import { useHighlighter } from '../../lib/highlight'
import { isNotFound } from '../../lib/problem'
import { safeHref } from '../../lib/safeHref'
import { CopyButton, ErrorState, LinkButton, Note, RouteLink, SeverityBadge, Skeleton } from '../../ui'
import type { RunSummary } from '../../model/types'
import { useInsights } from '../insights/api'
import type { FindingGroup } from '../insights/types'
import { WorkflowText } from '../run/WorkflowFile'
import { useRunWorkflowQuery } from '../run/workflowApi'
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
    <span className="mono muted">{g.detector}</span>
    <RouteLink
      className="wf-finding-run"
      to={href({ name: 'run', repo: g.worst.repo, id: g.worst.run_id, attempt: g.worst.attempt, tab: 'insights' })}
    >
      {g.runs} {g.runs === 1 ? 'run' : 'runs'}
    </RouteLink>
  </div>
)

/** The workflow file of the latest run, with the detector findings of this workflow placed on the job they name. */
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
  const link = safeHref(data?.url)
  if (isError && isNotFound(error)) return <Note icon="info">This workflow has no file to show.</Note>
  if (isError && !data) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (isLoading || !data) return <Skeleton lines={10} />
  return (
    <div className="wf-file">
      <div className="wf-file-bar">
        <span className="mono muted">
          {data.path} · {shortSha(data.sha)}
        </span>
        <span className="wf-file-actions">
          <CopyButton text={data.text} subject="workflow file" />
          {link ? (
            <LinkButton href={link} icon="external" external label="Open the workflow file on the provider">
              View on provider
            </LinkButton>
          ) : null}
        </span>
      </div>
      {placed.loose.length > 0 ? (
        <div className="wf-loose" role="group" aria-label="Findings without a line in this file">
          <span className="muted">Findings for this workflow without a line in the file</span>
          {placed.loose.map((g) => (
            <Finding key={`${g.detector}/${g.target}`} g={g} />
          ))}
        </div>
      ) : null}
      <WorkflowText file={data} highlighter={highlighter} notes={notes} />
      {data.truncated ? (
        <Note icon="alert" tone="warn">
          The file is long and is cut here.
        </Note>
      ) : null}
    </div>
  )
}
