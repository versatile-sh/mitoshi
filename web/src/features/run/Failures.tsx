import { lazy, Suspense, useState, type ReactNode } from 'react'
import { go } from '../../app/navigate'
import { href, replaceHash, runHref, type LogFocus } from '../../app/route'
import { plural } from '../../lib/format'
import { useMedia } from '../../lib/media'
import { useNow } from '../../lib/now'
import type { JobView, RunView } from '../../model/types'
import {
  Button,
  Cell,
  CopyButton,
  Empty,
  ErrorState,
  Icon,
  LinkButton,
  PanelSkeleton,
  RelativeTime,
  Segmented,
  Skeleton,
} from '../../ui'
import {
  deliveryLabel,
  excerptOf,
  failureAt,
  failureMarkdown,
  isRoot,
  jobsOf,
  problemsOf,
  splitQuarantined,
} from '../diagnosis/derive'
import { Excerpt } from '../diagnosis/Excerpt'
import type { DeliveryIssue, Diagnosis, Failure } from '../diagnosis/types'
import { hasLogs, useJobLog } from '../joblog/api'
import { JobLogs } from '../joblog/JobLogs'
import { isFailed } from './derive'
import { Detail, STACKED } from './Detail'
import { FailureBody } from './FailureBody'
import { FailureRow } from './FailureRow'
import { withFailure, withoutFailure, type RunRoute } from './tabs'
import './findings.css'

const BrowserFailures = lazy(() =>
  import('../e2e/BrowserFailures').then((m) => ({ default: m.BrowserFailures })),
)

type Reading = { currentData?: Diagnosis | undefined; error?: unknown; refetch: () => unknown }

const endedWords = (jobs: readonly JobView[]): string => {
  const count = (conclusion: string): number => jobs.filter((j) => j.conclusion === conclusion).length
  const passed = count('success')
  if (jobs.length === 0) return 'No job ran.'
  if (passed === jobs.length) return passed === 1 ? 'The only job passed.' : `All ${passed} jobs passed.`
  const parts = [
    [passed, 'passed'],
    [count('skipped'), 'skipped'],
    [count('cancelled'), 'cancelled'],
  ] as const
  const told = parts.filter(([n]) => n > 0).map(([n, word]) => `${n} ${word}`)
  return `${plural(jobs.length, 'job')}: ${told.join(', ')}.`
}

const NothingFailed = ({ view }: { view: RunView }) => {
  const jobs = view.jobs ?? []
  const { run } = view
  if (run.conclusion === 'startup_failure')
    return (
      <Empty title="This run did not start">
        <p>GitHub could not start the workflow, most often because its file is not valid.</p>
        {run.url ? (
          <LinkButton href={run.url} icon="external" external>
            Read the reason on GitHub
          </LinkButton>
        ) : null}
      </Empty>
    )
  if (run.status !== 'completed')
    return (
      <Empty title="No job failed so far">
        {jobs.filter((j) => j.status === 'completed').length} of {plural(jobs.length, 'job')} done. A failure
        shows up here when its job ends.
      </Empty>
    )
  return <Empty title="No job failed">{endedWords(jobs)}</Empty>
}

const Noticed = ({ list }: { list: readonly DeliveryIssue[] }) => {
  const now = useNow()
  return (
    <section aria-label="Also noticed">
      <h3 className="finding-group">Also noticed</h3>
      <ul className="finding-list">
        {list.map((d) => (
          <li key={`${d.kind}-${d.at}-${d.delivery_id ?? ''}`} className="noticed">
            <Icon name="alert" size={14} className="finding-mark is-warned" />
            <span className="finding-name">
              <span className="finding-title">{deliveryLabel[d.kind]}</span>
              <span className="noticed-text">{d.detail}</span>
            </span>
            <span className="finding-aside">
              <RelativeTime at={d.at} now={now} />
            </span>
          </li>
        ))}
      </ul>
    </section>
  )
}

type LogOfProps = { view: RunView; job: JobView; f: Failure; focus: LogFocus }

const LogOf = ({ view, job, f, focus }: LogOfProps) => {
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const { error } = useJobLog(run, job)
  const place = `${job.id}:${focus.step ?? ''}:${focus.line ?? ''}`
  if (error && excerptOf(f).lines.length > 0)
    return (
      <div className="failure-kept">
        <Excerpt f={f} />
        <p>The whole log could not be read. These lines were kept from it.</p>
      </div>
    )
  return (
    <JobLogs
      key={place}
      view={view}
      job={job}
      focus={focus}
      link={{ tab: 'failures', pane: 'logs', open: [f.id] }}
    />
  )
}

const jobsHit = (list: readonly Failure[]): number => new Set(list.flatMap(jobsOf)).size

type FailureListProps = {
  title: string
  note?: string
  list: readonly Failure[]
  row: (f: Failure) => ReactNode
}

const Group = ({ title, note, list, row }: FailureListProps) =>
  list.length === 0 ? null : (
    <section aria-label={title}>
      <h3 className="finding-group">
        {title} {note ? <span>{note}</span> : null}
      </h3>
      <ul className="finding-list">{list.map(row)}</ul>
    </section>
  )

type Shown = 'cause' | 'logs'

type OpenFailureProps = {
  f: Failure
  list: readonly Failure[]
  view: RunView
  route: RunRoute
  picked: boolean
  onOpen: (f: Failure) => void
}

const OpenFailure = ({ f, list, view, route, picked, onOpen }: OpenFailureProps) => {
  const stacked = useMedia(STACKED)
  const jobs = view.jobs ?? []
  const ids = jobsOf(f)
  const shown = route.job !== undefined && ids.includes(route.job) ? route.job : f.job_id
  const job = jobs.find((j) => j.id === shown)
  const own: LogFocus =
    shown === f.job_id
      ? {
          ...(f.step_number ? { step: f.step_number } : {}),
          ...(f.log_line ? { line: f.log_line } : {}),
        }
      : {}
  const asked: LogFocus = {
    ...(route.step ? { step: route.step } : {}),
    ...(route.line ? { line: route.line } : {}),
  }
  const focus = route.job === shown && (asked.step || asked.line) ? asked : own
  const explained = f.kind === 'gate' && list.some((x) => f.upstream?.includes(x.id))
  const reads = job !== undefined && hasLogs(view.run.provider)
  const show = (what: Shown) =>
    go(href(withFailure(route, f.id, shown, what === 'logs' ? 'logs' : undefined)))
  const pane: Shown = stacked && reads && route.pane === 'logs' ? 'logs' : 'cause'
  const inLog = shown === f.job_id && f.log_line !== undefined
  const below = stacked || !reads ? excerptOf(f).lines : inLog ? (f.excerpt ?? []) : []
  const log = reads ? <LogOf view={view} job={job} f={f} focus={focus} /> : <Excerpt f={f} />
  const body = (
    <FailureBody
      f={f}
      list={list}
      jobs={jobs}
      repo={view.run.repo}
      shown={shown}
      below={below}
      hrefOf={(x) => href(withFailure(route, x.id, x.job_id))}
      onOpen={onOpen}
      onJob={(id) => go(href(withFailure(route, f.id, id)))}
    />
  )
  return (
    <Detail
      id="failure"
      title={f.title}
      data={f}
      picked={picked}
      onClose={() => replaceHash(href(withoutFailure(route)))}
      views={
        stacked && reads ? (
          <Segmented<Shown>
            label="What to show of this failure"
            value={pane}
            onChange={show}
            options={[
              { value: 'cause', label: 'What happened' },
              { value: 'logs', label: 'Log' },
            ]}
          />
        ) : undefined
      }
      tools={
        job?.url ? (
          <LinkButton href={job.url} icon="external" external label="Open job on GitHub" />
        ) : undefined
      }
      actions={
        pane === 'logs' ? undefined : (
          <>
            {stacked && reads && !explained ? (
              <Button variant="ghost" onClick={() => show('logs')}>
                Show the log
              </Button>
            ) : null}
            <CopyButton text={() => failureMarkdown(f)} subject="this failure for AI" label="Copy for AI" />
            {job ? (
              <LinkButton href={runHref(route, { tab: 'jobs', job: shown })}>Open in Jobs</LinkButton>
            ) : null}
          </>
        )
      }
    >
      {pane === 'logs' ? log : body}
      {pane === 'logs' || explained ? null : stacked ? <Excerpt f={f} /> : log}
    </Detail>
  )
}

const useFirst = (list: readonly Failure[]): Failure | undefined => {
  const [start, setStart] = useState(list[0])
  if (!start && list[0]) setStart(list[0])
  return list.find((f) => f.id === start?.id) ?? list.find((f) => f.job_id === start?.job_id) ?? list[0]
}

export type FailuresProps = { view: RunView; route: RunRoute; diagnosis: Reading }

/** What failed in a run, the best place to start first, with the open one beside the list: what happened, what to do and its log at the line. */
export const Failures = ({ view, route, diagnosis }: FailuresProps) => {
  const stacked = useMedia(STACKED)
  const { currentData: data, error, refetch } = diagnosis
  const jobs = view.jobs ?? []
  const failed = jobs.some(isFailed)
  const title = failed || data?.failures?.length ? 'Why it failed' : 'Failures'
  const { active, quarantined } = splitQuarantined(problemsOf(data?.failures ?? [], jobs))
  const list = [...active, ...quarantined]
  const known = data !== undefined || Boolean(error)
  const first = useFirst(known ? list : [])
  if (!known)
    return (
      <div className="panel-frame pane-failures">
        <Cell size="fill" title={title}>
          <Skeleton lines={6} />
        </Cell>
        {failed && !stacked ? <PanelSkeleton /> : null}
      </div>
    )
  const placed = route.open !== undefined || route.step !== undefined || route.line !== undefined
  const at = failureAt(list, route)
  const open = at ?? first
  const show = (f: Failure) => go(href(withFailure(route, f.id, f.job_id)))
  const row = (f: Failure) => (
    <FailureRow key={f.id} f={f} jobs={jobs} open={!stacked && f === open} onOpen={show} />
  )
  const roots = active.filter(isRoot)
  const gates = active.filter((f) => f.kind === 'gate')
  const later = active.filter((f) => f.kind !== 'gate' && !isRoot(f))
  return (
    <div className="panel-frame pane-failures">
      <Cell
        id="failures"
        size="fill"
        title={title}
        meta={active.length > 0 ? `${jobsHit(active)} of ${plural(jobs.length, 'job')}` : undefined}
        menu={{ data: list }}
      >
        {error && !data ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
        {roots.length > 0 ? <ul className="finding-list">{roots.map(row)}</ul> : null}
        {active.length === 0 && data ? <NothingFailed view={view} /> : null}
        {active.length === 0 ? (
          <Suspense>
            <BrowserFailures run={{ repo: route.repo, id: route.id, attempt: route.attempt }} />
          </Suspense>
        ) : null}
        <Group title="Later failures" note="after a step or a job had failed" list={later} row={row} />
        <Group title="Gates" note="only report the result of other jobs" list={gates} row={row} />
        <Group
          title="Quarantined tests"
          note="failed, but not counted as a regression"
          list={quarantined}
          row={row}
        />
        {data?.delivery?.length ? <Noticed list={data.delivery} /> : null}
      </Cell>
      {open ? (
        <OpenFailure
          key={open.id}
          f={open}
          list={list}
          view={view}
          route={route}
          picked={placed && open === at}
          onOpen={show}
        />
      ) : null}
    </div>
  )
}
