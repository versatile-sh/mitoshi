import type { PointerEvent, ReactNode } from 'react'
import { poll, useSamplesQuery } from '../../api/api'
import type { LogFocus } from '../../app/route'
import { bytes, duration, pct, plural, signedDuration } from '../../lib/format'
import { stepLabel } from '../../model/read'
import type { JobView, Mode, RunView, Saturation, StepView } from '../../model/types'
import { Empty, Icon, Meter, RouteLink, ShareBar, StatusIcon, Tip, Tooltip } from '../../ui'
import { inRun } from '../context/target'
import { useDiagnosisQuery } from '../diagnosis/api'
import { jobsOf } from '../diagnosis/derive'
import type { Annotation, Failure } from '../diagnosis/types'
import { didRun, isWaiting, stepDuration } from './derive'
import { FailureMark } from './FailureMark'
import { Footprint } from './Footprint'
import { hasSamples, jobFacts, runnerOf, satHint, satLabel } from './jobFacts'
import { JobNotes } from './JobNotes'
import { stepMetrics } from './metrics'
import { notesOf, useRunAnnotationsQuery } from './runExtrasApi'
import { SAMPLER_DOCS } from './RunStats'

type Place = Pick<LogFocus, 'step' | 'line'>

const MOST_FAILURES = 4

const Fact = ({
  name,
  tip,
  note,
  children,
}: {
  name: string
  tip?: string | undefined
  note?: string
  children: ReactNode
}) => (
  <div>
    <dt>{tip ? <Tip tip={tip}>{name}</Tip> : name}</dt>
    <dd className="mono">
      {children}
      {note ? <span className="muted"> {note}</span> : null}
    </dd>
  </div>
)

const Facts = ({ job, waited, drift }: { job: JobView; waited: boolean; drift: number }) => {
  const facts = jobFacts(job, drift)
  const fp = job.footprint
  const timed = didRun(job)
  const { label, machine } = runnerOf(job)
  const moved =
    facts.diskRead + facts.diskWrite > 0
      ? `, ${bytes(facts.diskRead)} read, ${bytes(facts.diskWrite)} written`
      : ''
  return (
    <dl className="job-facts">
      <Fact name="Duration">{isWaiting(job) ? 'not started' : timed ? duration(facts.duration_s) : '–'}</Fact>
      {waited ? (
        <Fact name="Waited" tip="How long the job waited for a free machine before it started">
          {timed || isWaiting(job) ? duration(facts.queue_s) : '–'}
        </Fact>
      ) : null}
      {label ? (
        <Fact name="Runner" tip={machine ? `The machine: ${machine}` : undefined}>
          {label}
        </Fact>
      ) : null}
      {fp ? (
        <>
          <Fact
            name="CPU"
            tip="How busy the processors were. At its busiest is the level they stayed under for 95% of the time (p95), so one short peak does not count."
            note={`on average, ${pct(fp.cpu_p95)} at its busiest`}
          >
            {pct(fp.cpu_avg)}
          </Fact>
          <Fact name="Memory peak" note={`(${pct(fp.mem_peak_pct)} of the machine)`}>
            {bytes(fp.mem_peak)}
          </Fact>
          <Fact
            name="Disk wait"
            tip="How much of the time the processors did nothing but wait for the disk (I/O wait)"
            note={`of the time${moved}`}
          >
            {pct(fp.iowait_avg, 1)}
          </Fact>
        </>
      ) : null}
      {facts.saturation ? (
        <Fact name="Held back by" tip={satHint[facts.saturation]}>
          <span className="is-slow">{satLabel[facts.saturation]}</span>
        </Fact>
      ) : null}
    </dl>
  )
}

const placeIn = (f: Failure, job: JobView): Place => ({
  ...(f.step_number ? { step: f.step_number } : {}),
  ...(f.log_line && f.job_id === job.id ? { line: f.log_line } : {}),
})

const placeText = ({ step, line }: Place, job: JobView): string => {
  const own = job.step_views?.find((s) => s.number === step)
  return [own ? stepLabel(own.name).text : '', line ? `log line ${line}` : ''].filter(Boolean).join(', ')
}

type WhyProps = {
  failures: readonly Failure[]
  job: JobView
  more: string
  onOpen: (place: Place) => void
}

const Why = ({ failures, job, more, onOpen }: WhyProps) => {
  const hidden = failures.length - MOST_FAILURES
  return (
    <section className="job-why" aria-label="Why it failed">
      <ul>
        {failures.slice(0, MOST_FAILURES).map((f) => (
          <li
            key={f.id}
            data-context={inRun({ job: job.id, ...placeIn(f, job) })}
            data-context-text={f.message || f.title}
          >
            <button type="button" className="job-why-row" onClick={() => onOpen(placeIn(f, job))}>
              <FailureMark f={f} />
              <span className="job-why-text">
                <span>{f.title}</span>
                <span className="muted">{placeText(placeIn(f, job), job)}</span>
              </span>
              <Icon name="chevron-right" size={14} />
            </button>
          </li>
        ))}
      </ul>
      <p className="job-why-more">
        {hidden > 0 ? `${plural(hidden, 'more failure')}. ` : ''}
        <RouteLink to={more} className="goes">
          Open in Failures
        </RouteLink>
      </p>
    </section>
  )
}

const Progress = ({ s }: { s: StepView }) => {
  const p = s.progress
  const known = p && p.level !== 'indeterminate' ? p : null
  const done = known ? `${Math.round(known.pct)}% done${known.level === 'measured' ? '' : ', estimated'}` : ''
  return (
    <span className="step-progress">
      <Meter value={known?.pct ?? 0} indeterminate={!known} label={done || 'Progress unknown'} />
      <span>
        {known
          ? `${done}${known.eta_s > 0 ? `, ${duration(known.eta_s)} left` : ''}`
          : 'No earlier run to compare with yet'}
      </span>
    </span>
  )
}

const Change = ({ s }: { s: StepView }) => {
  const t = s.trend
  if (!t || t.verdict === 'unknown') return <span className="muted">–</span>
  return (
    <Tip
      tip={`Usually ${duration(t.p50_s)} in ${plural(t.n, 'earlier run')}; 9 of 10 took ${duration(t.p90_s)} or less`}
    >
      <span className={t.verdict === 'worse' ? 'is-slow' : t.verdict === 'better' ? '' : 'muted'}>
        {signedDuration(t.delta_s)}
      </span>
    </Tip>
  )
}

const FULL: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'CPU full',
  memory: 'Memory full',
  io: 'Disk busy',
}

const Load = ({ s }: { s: StepView }) => {
  const m = stepMetrics(s)
  if (m.saturation) return <span className="is-slow">{FULL[m.saturation]}</span>
  return <span className="muted">{m.cpu === null ? '–' : pct(m.cpu)}</span>
}

const usedBy = (s: StepView): string => {
  const m = stepMetrics(s)
  if (!m.sampled) return ''
  return [
    m.cpu === null ? '' : `${pct(m.cpu)} CPU`,
    m.mem === null ? '' : `${pct(m.mem)} memory`,
    m.diskRead > 0 ? `${bytes(m.diskRead)} read` : '',
    m.diskWrite > 0 ? `${bytes(m.diskWrite)} written` : '',
  ]
    .filter(Boolean)
    .join(', ')
}

const isCut = (el: Element | null): boolean => el !== null && el.scrollWidth > el.clientWidth

type StepRowProps = { s: StepView; drift: number; load: boolean; history: boolean; onOpen: () => void }

const StepRow = ({ s, drift, load, history, onOpen }: StepRowProps) => {
  const label = stepLabel(s.name)
  const used = usedBy(s)
  const running = s.status === 'in_progress'
  const idle = s.conclusion === 'skipped' || s.status === 'pending'
  const cells = (
    <>
      <span className="job-name">
        <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
        <span className="job-label">{label.text}</span>
      </span>
      {load ? <span className="step-load">{idle ? null : <Load s={s} />}</span> : null}
      {history ? <span className="step-change mono">{idle ? null : <Change s={s} />}</span> : null}
      <span className="step-share">{s.pct_of_job >= 0.5 ? <ShareBar value={s.pct_of_job} /> : null}</span>
      <span className="step-time mono">
        {s.conclusion === 'skipped'
          ? 'skipped'
          : s.status === 'pending'
            ? '–'
            : duration(stepDuration(s, drift))}
      </span>
    </>
  )
  if (idle) return <div className="job-row is-idle">{cells}</div>
  return (
    <Tooltip title={label.full} description={used} align="start">
      {(bind) => (
        <button
          {...bind}
          type="button"
          className={running ? 'job-row is-running' : 'job-row'}
          onPointerEnter={(e: PointerEvent<HTMLElement>) => {
            if (used || label.full !== label.text || isCut(e.currentTarget.querySelector('.job-label')))
              bind.onPointerEnter(e)
          }}
          onClick={onOpen}
        >
          {cells}
          <Icon name="chevron-right" size={14} />
          {running ? <Progress s={s} /> : null}
        </button>
      )}
    </Tooltip>
  )
}

const noSteps = (job: JobView): { title: string; children: string } => {
  if (job.conclusion === 'skipped')
    return { title: 'This job was skipped', children: 'Its condition was not met, so it ran no step.' }
  if (isWaiting(job))
    return { title: 'Waiting for a runner', children: 'The steps appear when the job starts.' }
  if (job.conclusion === 'cancelled')
    return { title: 'Cancelled before its first step', children: 'No runner did any work for this job.' }
  if (!job.conclusion)
    return {
      title: 'This job ended',
      children: 'Its result and its steps appear here once GitHub has told them.',
    }
  return { title: 'No steps reported', children: 'GitHub listed no step for this job.' }
}

const said = (a: Annotation, failures: readonly Failure[]): boolean =>
  failures.some((f) => f.title.includes(a.message) || f.message.includes(a.message))

export type JobStepsProps = {
  view: RunView
  job: JobView
  /** Over a job that this attempt did not run again: where its result is from. How long it waited then is not known. */
  before?: ReactNode
  drift: number
  mode: Mode
  toFailure: (id: string) => string
  onOpen: (place: Place) => void
}

/** Why a job failed, how long it took and each of its steps in order; a failure and a step open the log at their place. */
export const JobSteps = ({ view, job, before, drift, mode, toFailure, onOpen }: JobStepsProps) => {
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const steps = job.step_views ?? []
  const charted = view.has_samples && Boolean(job.footprint)
  const { currentData: samples } = useSamplesQuery(
    { ...run, job: job.id },
    { skip: !charted, ...poll(job.status === 'in_progress' && mode !== 'demo' ? 5000 : 0) },
  )
  const { currentData: noted } = useRunAnnotationsQuery(run, { skip: view.run.provider !== 'github' })
  const { currentData: diagnosis } = useDiagnosisQuery(run)
  const failures = (diagnosis?.failures ?? []).filter((f) => jobsOf(f).includes(job.id))
  const [first] = failures
  const notes = (notesOf(noted, job.id)?.annotations ?? []).filter((a) => !said(a, failures))
  const load = steps.some((s) => stepMetrics(s).cpu !== null)
  const history = steps.some((s) => s.trend && s.trend.verdict !== 'unknown')
  if (job.conclusion === 'skipped') return <Empty {...noSteps(job)} />
  return (
    <div className="job-steps">
      {before}
      {first ? <Why failures={failures} job={job} more={toFailure(first.id)} onOpen={onOpen} /> : null}
      <Facts job={job} waited={before === undefined} drift={drift} />
      {steps.length === 0 ? (
        <Empty {...noSteps(job)} />
      ) : (
        <div
          className={['jobs is-steps', load ? 'has-load' : '', history ? 'has-change' : '']
            .filter(Boolean)
            .join(' ')}
        >
          <div className="jobs-head">
            <span>Step</span>
            {load ? (
              <span className="step-load">
                <Tip tip="CPU used on average; it names CPU, memory or disk when the step used all of it">
                  Load
                </Tip>
              </span>
            ) : null}
            {history ? (
              <span className="step-change">
                <Tip tip="Change against the usual time of the same step in earlier runs">vs usual</Tip>
              </span>
            ) : null}
            <span className="step-share">
              <Tip tip="Part of the time of the job">Share</Tip>
            </span>
            <span className="step-time">Time</span>
          </div>
          <ol className="jobs-list">
            {steps.map((s) => (
              <li key={s.number} data-context={inRun({ job: job.id, step: s.number })}>
                <StepRow
                  s={s}
                  drift={drift}
                  load={load}
                  history={history}
                  onOpen={() => onOpen({ step: s.number })}
                />
              </li>
            ))}
          </ol>
        </div>
      )}
      {charted ? <Footprint samples={samples ?? []} steps={steps} hasSampler={view.has_samples} /> : null}
      {notes.length > 0 ? <JobNotes job={job.id} notes={notes} /> : null}
      {hasSamples(jobFacts(job, drift)) || steps.length === 0 ? null : (
        <p className="job-unmeasured">
          CPU and memory are not measured for this job.{' '}
          <a href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
            How to measure them <Icon name="external" size={12} />
          </a>
        </p>
      )}
    </div>
  )
}
