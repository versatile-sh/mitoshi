import { useState } from 'react'
import { href } from '../../app/route'
import { duration, pct } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import { Badge, Button, Meter, RouteLink, StatusIcon } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Caret } from '../run/Caret'
import { capPassing, isFailingState, type JobNode, type WorkflowNode } from './derive'
import { GuidedEmpty } from '../onboarding/empty'

const PASSING_SHOWN = 6

const JobBody = ({ job }: { job: JobNode }) => (
  <>
    <StatusIcon status={job.status} conclusion={job.conclusion} />
    <ClipText className="pr-job-name" tabbable={false}>
      {job.name}
    </ClipText>
    <span className="pr-job-progress">
      {job.progressPct !== null ? (
        <>
          <span className="pr-job-meter">
            <Meter value={job.progressPct} label={`${job.name} progress`} />
          </span>
          <span className="mono">{pct(job.progressPct)}</span>
        </>
      ) : null}
    </span>
    <span className="pr-job-time mono muted">{job.duration_s > 0 ? duration(job.duration_s) : '–'}</span>
  </>
)

const JobRow = ({ job, repo, node }: { job: JobNode; repo: string; node: WorkflowNode }) => {
  const cls = isFailingState(job.status, job.conclusion) ? 'pr-job is-failed' : 'pr-job'
  if (node.runId !== null)
    return (
      <li>
        <RouteLink
          className={cls}
          to={href({
            name: 'run',
            repo,
            id: node.runId,
            attempt: node.attempt,
            ...(job.jobId === null ? {} : { job: job.jobId }),
          })}
        >
          <JobBody job={job} />
        </RouteLink>
      </li>
    )
  return (
    <li>
      {job.url ? (
        <a className={cls} href={safeHref(job.url)} target="_blank" rel="noreferrer noopener">
          <JobBody job={job} />
        </a>
      ) : (
        <div className={cls}>
          <JobBody job={job} />
        </div>
      )}
    </li>
  )
}

const WorkflowSection = ({ node, repo }: { node: WorkflowNode; repo: string }) => {
  const [open, setOpen] = useState(false)
  const { head, rest } = capPassing(node.jobs, PASSING_SHOWN)
  const rows = open ? node.jobs : head
  return (
    <section className="pr-wf" aria-label={node.name}>
      <header className="pr-wf-head">
        <StatusIcon status={node.status} conclusion={node.conclusion} />
        <h3 className="pr-wf-name">{node.name}</h3>
        {node.runId !== null ? (
          <RouteLink
            className="mono muted"
            to={href({ name: 'run', repo, id: node.runId, attempt: node.attempt })}
          >
            run #{node.runId}
          </RouteLink>
        ) : null}
        {node.failing > 0 ? <Badge tone="danger">{node.failing} failed</Badge> : null}
        <span className="pr-wf-stats mono muted">
          {node.jobsDone}/{node.jobsTotal} jobs · {duration(node.duration_s)}
        </span>
        {node.progressPct !== null ? (
          <span className="pr-wf-progress">
            <Meter value={node.progressPct} label={`${node.name} progress`} />
            <span className="mono">{pct(node.progressPct)}</span>
          </span>
        ) : null}
      </header>
      <ul className="pr-jobs">
        {rows.map((j) => (
          <JobRow key={j.key} job={j} repo={repo} node={node} />
        ))}
      </ul>
      {rest.length > 0 ? (
        <Button variant="ghost" aria-expanded={open} onClick={() => setOpen(!open)}>
          <Caret open={open} />
          {open ? 'Show fewer jobs' : `Show ${rest.length} more passing jobs`}
        </Button>
      ) : null}
    </section>
  )
}

/** Workflow runs on the head commit, each with its jobs, failing and running ones first. */
export const PrWorkflows = ({ nodes, repo }: { nodes: WorkflowNode[]; repo: string }) => {
  if (nodes.length === 0)
    return (
      <GuidedEmpty
        title="No workflow runs on this commit yet"
        why="Runs and their jobs appear here as soon as a workflow starts for the latest commit."
        action={{
          kind: 'link',
          href: `https://github.com/${repo}/actions`,
          label: 'Open Actions on GitHub',
          external: true,
        }}
      />
    )
  return (
    <div className="pr-wfs">
      {nodes.map((n) => (
        <WorkflowSection key={n.key} node={n} repo={repo} />
      ))}
    </div>
  )
}
