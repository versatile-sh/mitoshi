import { Fragment, useState } from 'react'
import { href, runHref } from '../../app/route'
import { plural, shortSha } from '../../lib/format'
import { safeHref } from '../../lib/safeHref'
import {
  Badge,
  Cell,
  ClipLink,
  Icon,
  LinkButton,
  RelativeTime,
  Skeleton,
  StatusIcon,
  statusLook,
} from '../../ui'
import { useDiagnosisQuery } from '../diagnosis/api'
import { kindLabel, messageOf } from '../diagnosis/derive'
import { Excerpt } from '../diagnosis/Excerpt'
import type { Failure } from '../diagnosis/types'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty } from '../onboarding/empty'
import { Caret } from '../run/Caret'
import { Took } from '../runs/Took'
import type { WorkflowDelta } from './baseline'
import { causesOf } from './causes'
import {
  isFailingState,
  openAtFirst,
  splitPassing,
  treeSummary,
  type JobNode,
  type WorkflowNode,
} from './derive'
import { Fold } from './Fold'
import type { SilentHead } from './head'
import { branchRunsUrl, lastPipelineTab } from './pipeline'
import { VersusBase } from './PrTiles'
import type { Check, PrSummary } from './types'

const INFO =
  'Every check of the latest commit by workflow, what needs a look first. A job opens in the pipeline of this pull request, on its log when it failed.'

const EXCERPT_LINES = 5
const MOST_EXCERPTS = 3
const PASSING_SHOWN = 8

const pipelineOf = (pr: PrSummary, run: number): string =>
  href({ name: 'pr', repo: pr.repo, number: pr.number, tab: lastPipelineTab(), run })

type JobProps = { job: JobNode; node: WorkflowNode; pr: PrSummary }

const JobName = ({ job, node, pr }: JobProps) => {
  if (node.runId !== null && job.jobId !== null) {
    const failed = isFailingState(job.status, job.conclusion)
    return (
      <ClipLink
        className="fold-row-name row-link"
        to={href({
          name: 'pr',
          repo: pr.repo,
          number: pr.number,
          tab: lastPipelineTab(),
          run: node.runId,
          job: job.jobId,
          ...(failed ? { pane: 'logs' } : {}),
        })}
        data-context={runHref({ repo: pr.repo, id: node.runId, attempt: node.attempt }, { job: job.jobId })}
        tip={job.name}
      >
        {job.name}
      </ClipLink>
    )
  }
  const out = job.url ? safeHref(job.url) : undefined
  return out ? (
    <a className="fold-row-name fold-out row-link" href={out} target="_blank" rel="noreferrer noopener">
      <span className="clip">{job.name}</span>
      <Icon name="external" size={12} />
    </a>
  ) : (
    <ClipText className="fold-row-name" tabbable={false}>
      {job.name}
    </ClipText>
  )
}

const Job = (props: JobProps) => {
  const { job } = props
  return (
    <li className="fold-row">
      <StatusIcon status={job.status} conclusion={job.conclusion} size={14} />
      <JobName {...props} />
      <span>
        {job.required && isFailingState(job.status, job.conclusion) ? (
          <Badge tone="danger">required</Badge>
        ) : null}
      </span>
      <span className="fold-row-time mono">
        <Took of={job} />
      </span>
    </li>
  )
}

const Why = ({ f, whole }: { f: Failure; whole: boolean }) => {
  const message = whole ? messageOf(f, f.excerpt ?? []) : ''
  const kind = kindLabel[f.kind]
  return (
    <li className="check-why">
      <p>
        {f.title.toLowerCase().startsWith(kind.toLowerCase()) ? null : <span className="muted">{kind} </span>}
        {f.title}
      </p>
      {whole ? <Excerpt f={f} most={EXCERPT_LINES} /> : null}
      {message && !f.excerpt?.length ? <p className="muted">{message}</p> : null}
    </li>
  )
}

const FailedJobs = ({ jobs, node, pr }: { jobs: readonly JobNode[]; node: WorkflowNode; pr: PrSummary }) => {
  const { data, isLoading } = useDiagnosisQuery(
    { repo: pr.repo, id: node.runId ?? 0, attempt: node.attempt },
    { skip: node.runId === null },
  )
  const causes = causesOf(jobs, data?.failures ?? [])
  return (
    <>
      {causes.map((cause, i) => (
        <Fragment key={cause.key}>
          {cause.jobs.map((job) => (
            <Job key={job.key} job={job} node={node} pr={pr} />
          ))}
          {cause.failure ? (
            <Why f={cause.failure} whole={i < MOST_EXCERPTS} />
          ) : isLoading && i === causes.length - 1 ? (
            <li className="check-why is-waiting">
              <Skeleton lines={3} />
            </li>
          ) : null}
        </Fragment>
      ))}
    </>
  )
}

const Passing = ({
  jobs,
  node,
  pr,
  alone,
}: { jobs: readonly JobNode[]; alone: boolean } & Omit<JobProps, 'job'>) => {
  const [open, setOpen] = useState(false)
  const first = alone ? PASSING_SHOWN : 0
  const rest = jobs.length - first
  const shown = open || rest <= 0 ? jobs : jobs.slice(0, first)
  return (
    <>
      {alone ? shown.map((job) => <Job key={job.key} job={job} node={node} pr={pr} />) : null}
      {rest > 0 ? (
        <li>
          <button
            type="button"
            className="fold-row fold-rest"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            <Caret open={open} />
            <span className="fold-row-name">{plural(rest, alone ? 'other passing job' : 'passing job')}</span>
          </button>
        </li>
      ) : null}
      {!alone && open ? shown.map((job) => <Job key={job.key} job={job} node={node} pr={pr} />) : null}
    </>
  )
}

const progressOf = (node: WorkflowNode): string => {
  if (node.jobsTotal === 0) return node.status === 'completed' ? 'no job ran' : 'no job yet'
  const things = node.runId === null ? 'check' : 'job'
  return node.jobsDone === node.jobsTotal
    ? plural(node.jobsTotal, things)
    : `${node.jobsDone} of ${plural(node.jobsTotal, things)} done`
}

type WorkflowProps = {
  node: WorkflowNode
  pr: PrSummary
  delta: WorkflowDelta | undefined
  open: boolean
  onFold: (key: string) => void
}

const Workflow = ({ node, pr, delta, open, onFold }: WorkflowProps) => {
  const { runId } = node
  const { open: look, passing } = splitPassing(node.jobs)
  const failed = look.filter((j) => isFailingState(j.status, j.conclusion))
  const others = look.filter((j) => !failed.includes(j))
  return (
    <Fold
      open={open}
      onFold={() => onFold(node.key)}
      label={`Jobs of ${node.name}`}
      leads={runId !== null}
      mark={<StatusIcon status={node.status} conclusion={node.conclusion} size={14} />}
      name={
        runId === null ? (
          <ClipText className="fold-name" tabbable={false}>
            {node.name}
          </ClipText>
        ) : (
          <ClipLink
            className="fold-name row-link"
            to={pipelineOf(pr, runId)}
            data-context={runHref({ repo: pr.repo, id: runId, attempt: node.attempt })}
            tip={node.name}
          >
            {node.name}
          </ClipLink>
        )
      }
      end={
        <span className="mono">
          <Took of={node} />
        </span>
      }
      foot={
        <>
          {node.number ? <span className="mono">#{node.number}</span> : null}
          {node.failing > 0 ? (
            <Badge tone="danger">{node.jobsTotal > 0 ? `${node.failing} failed` : 'did not start'}</Badge>
          ) : null}
          <span>{progressOf(node)}</span>
          {delta ? <VersusBase d={delta} base={pr.base} /> : null}
        </>
      }
    >
      <ul className="fold-rows" aria-label={`Jobs of ${node.name}`}>
        {failed.length > 0 ? <FailedJobs jobs={failed} node={node} pr={pr} /> : null}
        {others.map((job) => (
          <Job key={job.key} job={job} node={node} pr={pr} />
        ))}
        <Passing jobs={passing} node={node} pr={pr} alone={look.length === 0} />
      </ul>
    </Fold>
  )
}

const NoRun = ({ pr, silent, now }: { pr: PrSummary; silent: SilentHead; now: number }) => {
  const { reason, last } = silent
  return (
    <section className="pr-silent" aria-label="Latest commit">
      <p className="pr-norun-title">
        <Icon name="alert" size={16} />
        No CI run on the latest commit, <span className="mono">{shortSha(pr.head_sha)}</span>
      </p>
      <p className="pr-norun-why">{reason}</p>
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

const NONE: ReadonlySet<string> = new Set()

/** The workflows that are open: those that need a look open when they come in, and after that only the reader opens and closes them. */
const useOpenWorkflows = (nodes: readonly WorkflowNode[]) => {
  const [seen, setSeen] = useState(NONE)
  const [open, setOpen] = useState(NONE)
  if (nodes.some((n) => !seen.has(n.key))) {
    setSeen(new Set([...seen, ...nodes.map((n) => n.key)]))
    setOpen(new Set([...open, ...openAtFirst(nodes).filter((key) => !seen.has(key))]))
  }
  const fold = (key: string): void => {
    const next = new Set(open)
    if (!next.delete(key)) next.add(key)
    setOpen(next)
  }
  return { open, fold }
}

export type PrChecksProps = {
  nodes: readonly WorkflowNode[]
  checks: readonly Check[]
  pr: PrSummary
  silent: SilentHead | null
  deltas: ReadonlyMap<number, WorkflowDelta>
  room: boolean
  now: number
}

/** The checks of the latest commit by workflow, the ones that need a look open and first, with what broke a failed job under it; when no workflow ran there, why and the last run of the branch. */
export const PrChecks = ({ nodes, checks, pr, silent, deltas, room, now }: PrChecksProps) => {
  const { open, fold } = useOpenWorkflows(nodes)
  return (
    <Cell
      id="pr-checks"
      size={room ? 'fill' : 'grow'}
      body="list"
      title="Checks"
      meta={treeSummary(nodes)}
      info={INFO}
      data={checks}
    >
      {silent ? <NoRun pr={pr} silent={silent} now={now} /> : null}
      {nodes.length > 0 ? (
        <ul className="folds" aria-label="Checks by workflow">
          {nodes.map((n) => (
            <Workflow
              key={n.key}
              node={n}
              pr={pr}
              delta={deltas.get(n.runId ?? 0)}
              open={open.has(n.key)}
              onFold={fold}
            />
          ))}
        </ul>
      ) : silent ? null : (
        <GuidedEmpty
          title="No workflow runs on this commit yet"
          why="Runs and their jobs appear here as soon as a workflow starts for the latest commit."
          action={{ kind: 'link', href: branchRunsUrl(pr), label: 'Open Actions on GitHub', external: true }}
        />
      )}
    </Cell>
  )
}
