import { useState } from 'react'
import { href } from '../../app/route'
import { duration, pct, plural, shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import type { RunSummary } from '../../model/types'
import {
  Badge,
  Button,
  Delta,
  Icon,
  LinkButton,
  Meter,
  RelativeTime,
  RouteLink,
  Skeleton,
  StatusIcon,
  statusLook,
  Tip,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import type { WorkflowDelta } from './baseline'
import { capPassing, isFailingState, type JobNode, type WorkflowNode } from './derive'
import { GuidedEmpty } from '../onboarding/empty'
import { branchRunsUrl } from './pipeline'
import type { PrSummary } from './types'

const PASSING_SHOWN = 6

const pipelineOf = (pr: PrSummary, run: number): string =>
  href({ name: 'pr', repo: pr.repo, number: pr.number, tab: 'pipeline', run })

const JobBody = ({ job, external = false }: { job: JobNode; external?: boolean }) => (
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
    <span className="pr-job-go" aria-hidden>
      <Icon name={external ? 'external' : 'chevron-right'} size={14} />
    </span>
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
            tab: 'graph',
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
          <JobBody job={job} external />
        </a>
      ) : (
        <div className={`${cls} is-still`}>
          <JobBody job={job} />
        </div>
      )}
    </li>
  )
}

const VersusBase = ({ d, base }: { d: WorkflowDelta; base: string }) => (
  <Tip
    tip={`${duration(d.head_s)} here against ${duration(d.base_s)}, the median of ${plural(d.samples, 'successful run')} on ${base}`}
  >
    <span className="pr-vs">
      <Delta pct={d.pct} steady />
      <span className="muted">vs {base}</span>
    </span>
  </Tip>
)

type SectionProps = { node: WorkflowNode; pr: PrSummary; delta: WorkflowDelta | undefined }

const WorkflowSection = ({ node, pr, delta }: SectionProps) => {
  const [open, setOpen] = useState(false)
  const { head, rest } = capPassing(node.jobs, PASSING_SHOWN)
  const rows = open ? node.jobs : head
  return (
    <section className="pr-wf" aria-label={node.name}>
      <header className="pr-wf-head">
        <StatusIcon status={node.status} conclusion={node.conclusion} />
        <h3 className="pr-wf-name">{node.name}</h3>
        {node.number ? <span className="mono muted">#{node.number}</span> : null}
        {node.failing > 0 ? (
          <Badge tone="danger">{node.jobsTotal > 0 ? `${node.failing} failed` : 'did not start'}</Badge>
        ) : null}
        <span className="pr-wf-stats mono muted">
          {node.jobsTotal > 0
            ? `${node.jobsDone}/${node.jobsTotal} ${node.runId === null ? 'checks' : 'jobs'} · `
            : ''}
          {duration(node.duration_s)}
        </span>
        {delta ? <VersusBase d={delta} base={pr.base} /> : null}
        {node.progressPct !== null ? (
          <span className="pr-wf-progress">
            <Meter value={node.progressPct} label={`${node.name} progress`} />
            <span className="mono">{pct(node.progressPct)}</span>
          </span>
        ) : null}
        {node.runId !== null ? (
          <LinkButton
            variant="secondary"
            icon="workflow"
            href={pipelineOf(pr, node.runId)}
            label={`Open pipeline of ${node.name}`}
          >
            Open pipeline
          </LinkButton>
        ) : null}
      </header>
      {rows.length > 0 ? (
        <ul className="pr-jobs">
          {rows.map((j) => (
            <JobRow key={j.key} job={j} repo={pr.repo} node={node} />
          ))}
        </ul>
      ) : null}
      {rest.length > 0 ? (
        <Button
          variant="ghost"
          icon={open ? 'chevron-down' : 'chevron-right'}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? 'Show fewer jobs' : `Show ${rest.length} more passing jobs`}
        </Button>
      ) : null}
    </section>
  )
}

/** Why nothing ran on the latest commit, and the newest run the branch has: undefined while it is being read, null when there is none. */
export type SilentHead = { reason: string; last: RunSummary | null | undefined }

const NoRun = ({ pr, silent, now }: { pr: PrSummary; silent: SilentHead; now: number }) => {
  const { reason, last } = silent
  return (
    <section className="pr-silent" aria-label="Latest commit">
      <div className="pr-silent-text">
        <p className="pr-norun-title">
          <Icon name="alert" size={16} />
          No CI run on the latest commit, <span className="mono">{shortSha(pr.head_sha)}</span>
        </p>
        <p className="pr-norun-why">{reason}</p>
      </div>
      {last === null ? null : (
        <div className="pr-silent-last">
          {last === undefined ? (
            <Skeleton lines={1} />
          ) : (
            <>
              <StatusIcon status={last.status} conclusion={last.conclusion} />
              <span className="pr-silent-run">
                Last run: {last.workflow} {last.number ? `#${last.number}` : ''}{' '}
                {statusLook(last.status, last.conclusion).label.toLowerCase()} on{' '}
                <span className="mono">{shortSha(last.sha)}</span>,{' '}
                <RelativeTime at={last.created_at} now={now} />
              </span>
              <LinkButton variant="primary" icon="workflow" href={pipelineOf(pr, last.id)}>
                Open last pipeline
              </LinkButton>
            </>
          )}
        </div>
      )}
    </section>
  )
}

export type PrWorkflowsProps = {
  nodes: WorkflowNode[]
  pr: PrSummary
  now: number
  silent: SilentHead | null
  deltas?: ReadonlyMap<string, WorkflowDelta>
}

/** Workflow runs on the latest commit, each with its jobs, failing and running ones first, and the button that opens its pipeline; when nothing ran there, why and the newest run of the branch. */
export const PrWorkflows = ({ nodes, pr, now, silent, deltas }: PrWorkflowsProps) => {
  if (nodes.length === 0 && !silent)
    return (
      <GuidedEmpty
        title="No workflow runs on this commit yet"
        why="Runs and their jobs appear here as soon as a workflow starts for the latest commit."
        action={{ kind: 'link', href: branchRunsUrl(pr), label: 'Open Actions on GitHub', external: true }}
      />
    )
  return (
    <div className="pr-wfs">
      {silent ? <NoRun pr={pr} silent={silent} now={now} /> : null}
      {nodes.map((n) => (
        <WorkflowSection key={n.key} node={n} pr={pr} delta={deltas?.get(n.name.toLowerCase())} />
      ))}
    </div>
  )
}
