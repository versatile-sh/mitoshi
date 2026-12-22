import { useLayoutEffect, useRef, useState, type KeyboardEvent } from 'react'
import { runHref } from '../../app/route'
import { bytes, duration, metric, pct } from '../../lib/format'
import { scrollBehavior } from '../../lib/motion'
import { stepLabel } from '../../model/read'
import type { Finding, JobView, RunView, StepView } from '../../model/types'
import {
  Badge,
  Button,
  Cell,
  Empty,
  LinkButton,
  Meter,
  Note,
  Segmented,
  SeverityBadge,
  ShareBar,
  StatusIcon,
  Tip,
  Tooltip,
} from '../../ui'
import { StepLog } from '../joblog/StepLog'
import { LiveTests, useRunningCount } from '../livetests/LiveTests'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { isFailed, stepDuration } from './derive'
import { findingsOfJob, hasSamples, jobFacts, satHint, satLabel, type JobFacts } from './jobFacts'
import { stepMetrics } from './metrics'
import { SAMPLER_DOCS } from './RunStats'
import './detail.css'

type DetailTab = 'steps' | 'findings' | 'tests'

const reveal = (el: HTMLElement | null): void => {
  el?.scrollIntoView({ block: 'nearest', behavior: scrollBehavior() })
}

const FindingList = ({ findings }: { findings: Finding[] }) =>
  findings.length === 0 ? (
    <Empty title="No findings for this job" />
  ) : (
    <ul className="detail-findings">
      {findings.map((f) => (
        <li key={f.id}>
          <span className="detail-find-head">
            <SeverityBadge severity={f.severity} />
            <span className="mono muted">{f.detector}</span>
            {f.provisional ? <Badge tone="neutral">provisional</Badge> : null}
          </span>
          <span className="detail-find-title">{f.title}</span>
          {f.vs ? <span className="muted detail-find-note">{f.vs}</span> : null}
          {Object.keys(f.evidence).length > 0 ? (
            <dl className="detail-evidence">
              {Object.entries(f.evidence).map(([k, m]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd className="mono">{metric(m)}</dd>
                </div>
              ))}
            </dl>
          ) : null}
          {f.action.text ? <span className="muted detail-find-note">{f.action.text}</span> : null}
        </li>
      ))}
    </ul>
  )

const Facts = ({ facts, job }: { facts: JobFacts; job: JobView }) => {
  const sampled = hasSamples(facts)
  return (
    <div className="detail-facts-block">
      <dl className="detail-facts">
        <div>
          <dt>Wall</dt>
          <dd className="mono">{duration(facts.duration_s)}</dd>
        </div>
        <div>
          <dt>Queued</dt>
          <dd className="mono">{duration(facts.queue_s)}</dd>
        </div>
        {sampled ? (
          <>
            <div>
              <dt>CPU avg</dt>
              <dd className="mono">{pct(facts.cpu)}</dd>
            </div>
            <div>
              <dt>Memory {facts.memKind === 'avg' ? 'avg' : 'peak'}</dt>
              <dd className="mono">
                {pct(facts.mem)}
                {job.footprint ? <span className="muted"> {bytes(job.footprint.mem_peak)} peak</span> : null}
              </dd>
            </div>
          </>
        ) : null}
        {facts.diskRead + facts.diskWrite > 0 ? (
          <>
            <div>
              <dt>Disk read</dt>
              <dd className="mono">{bytes(facts.diskRead)}</dd>
            </div>
            <div>
              <dt>Disk written</dt>
              <dd className="mono">{bytes(facts.diskWrite)}</dd>
            </div>
          </>
        ) : null}
        {facts.saturation ? (
          <div>
            <dt>Saturation</dt>
            <dd>
              <Tip tip={satHint[facts.saturation]}>
                <Badge tone="warn">{satLabel[facts.saturation]}</Badge>
              </Tip>
            </dd>
          </div>
        ) : null}
      </dl>
      {sampled ? null : (
        <Note icon="cpu">
          CPU and memory are not measured for this job: the sampler step is not on it.{' '}
          <a href={SAMPLER_DOCS} target="_blank" rel="noreferrer noopener">
            How to add it
          </a>
        </Note>
      )}
    </div>
  )
}

const Progress = ({ s }: { s: StepView }) => {
  const p = s.progress
  return (
    <span className="detail-step-prog">
      {p && p.level !== 'indeterminate' ? (
        <>
          <Meter value={p.pct} label={`${Math.round(p.pct)}% ${p.level}`} />
          <span className="mono">{Math.round(p.pct)}%</span>
        </>
      ) : (
        <Meter value={0} indeterminate label="Progress unknown" />
      )}
    </span>
  )
}

const stepId = (job: JobView, step: number): string => `job-${job.id}-step-${step}`

type StepsProps = { job: JobView; drift: number; onOpen: (step: number) => void }

const Steps = ({ job, drift, onOpen }: StepsProps) => {
  const steps = job.step_views ?? []
  if (steps.length === 0) return <Empty title="No steps reported yet" />
  return (
    <ol className="detail-steps">
      {steps.map((s) => {
        const running = s.status === 'in_progress'
        const m = stepMetrics(s)
        const label = stepLabel(s.name)
        return (
          <li key={s.number} className={running ? 'is-running' : undefined}>
            <Tooltip title={label.full} description="Read its log here">
              {(bind) => (
                <button
                  {...bind}
                  type="button"
                  id={stepId(job, s.number)}
                  className="detail-step"
                  onClick={() => onOpen(s.number)}
                >
                  <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
                  <span className="detail-step-name">{label.text}</span>
                  <span className="mono detail-step-dur">
                    {s.status === 'pending' ? '–' : duration(stepDuration(s, drift))}
                  </span>
                  {m.sampled ? (
                    <span className="detail-step-meta mono muted">
                      {m.cpu !== null ? `cpu ${Math.round(m.cpu)}%` : ''}
                      {m.mem !== null ? ` · mem ${Math.round(m.mem)}%` : ''}
                      {m.diskRead + m.diskWrite > 0
                        ? ` · ${bytes(m.diskRead)} read ${bytes(m.diskWrite)} written`
                        : ''}
                    </span>
                  ) : null}
                  {running ? (
                    <Progress s={s} />
                  ) : s.pct_of_job > 0 ? (
                    <span className="detail-step-share">
                      <ShareBar value={s.pct_of_job} />
                    </span>
                  ) : null}
                </button>
              )}
            </Tooltip>
          </li>
        )
      })}
    </ol>
  )
}

type OneStepProps = { view: RunView; job: JobView; step: StepView; drift: number; onBack: () => void }

const OneStep = ({ view, job, step, drift, onBack }: OneStepProps) => {
  const label = stepLabel(step.name)
  const leave = (e: KeyboardEvent<HTMLElement>) => {
    if (e.key !== 'Escape' || (e.target instanceof HTMLInputElement && e.target.value !== '')) return
    e.preventDefault()
    e.stopPropagation()
    onBack()
  }
  return (
    <section className="detail-log" aria-label={`Log of ${label.full}`} onKeyDown={leave}>
      <div className="detail-log-head">
        <Button variant="ghost" icon="arrow-left" aria-label="Back to all steps" autoFocus onClick={onBack}>
          Steps
        </Button>
        <StatusIcon status={step.status} conclusion={step.conclusion} size={14} />
        <Tip tip={label.full}>
          <span className="detail-step-name">{label.text}</span>
        </Tip>
        <span className="mono detail-step-dur">
          {step.status === 'pending' ? '–' : duration(stepDuration(step, drift))}
        </span>
      </div>
      <StepLog view={view} job={job} step={step} />
    </section>
  )
}

export type JobDetailProps = {
  view: RunView
  job: JobView
  drift: number
  step?: number | undefined
  onClose: () => void
}

/** The side panel of one job: its times, CPU and memory, then its steps, findings or tests; a step opens its log in the same place, at once when the address names one. */
export const JobDetail = ({ view, job, drift, step: asked, onClose }: JobDetailProps) => {
  const [tab, setTab] = useState<DetailTab>('steps')
  const [open, setOpen] = useState<number | null>(asked ?? null)
  const [seen, setSeen] = useState(asked)
  if (seen !== asked) {
    setSeen(asked)
    setOpen(asked ?? null)
  }
  const left = useRef<{ step: number; top: number } | null>(null)
  const panel = useRef<HTMLElement>(null)
  const step = (job.step_views ?? []).find((s) => s.number === open)
  const scroller = () => panel.current?.querySelector<HTMLElement>('.cell-body') ?? null
  const read = (n: number) => {
    left.current = { step: n, top: scroller()?.scrollTop ?? 0 }
    setOpen(n)
  }
  useLayoutEffect(
    function returnToTheStep() {
      if (open !== null || left.current === null) return
      const box = scroller()
      if (box) box.scrollTop = left.current.top
      document.getElementById(stepId(job, left.current.step))?.focus({ preventScroll: true })
      left.current = null
    },
    [open, job],
  )
  useLayoutEffect(function showThePanel() {
    reveal(panel.current)
  }, [])
  const facts = jobFacts(job, drift)
  const findings = findingsOfJob(view.analysis.findings ?? [], job)
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const running = useRunningCount(run, job.id)
  return (
    <aside className="job-detail" id="job-detail" aria-label={`Details of ${job.name}`} ref={panel}>
      <Cell
        size="fill"
        title={job.name}
        meta={job.runner_name || job.os || undefined}
        actions={
          <>
            <ExtensionLinks
              on="job"
              values={{ ...runValues(view.run), job_id: job.id, job: job.name, runner: job.runner_name }}
            />
            {job.url ? (
              <LinkButton href={job.url} icon="external" external label="Open job on GitHub" />
            ) : null}
            <Button variant="ghost" icon="x" aria-label="Close job details" onClick={onClose} />
          </>
        }
      >
        {step ? (
          <OneStep view={view} job={job} step={step} drift={drift} onBack={() => setOpen(null)} />
        ) : (
          <div className="detail-body">
            <Facts facts={facts} job={job} />
            <div className="detail-bar">
              <Segmented<DetailTab>
                label="Job detail view"
                value={tab}
                onChange={setTab}
                options={[
                  { value: 'steps', label: 'Steps' },
                  {
                    value: 'findings',
                    label: findings.length > 0 ? `Findings ${findings.length}` : 'Findings',
                  },
                  { value: 'tests', label: running > 0 ? `Tests ${running}` : 'Tests' },
                ]}
              />
              {isFailed(job) ? (
                <LinkButton href={runHref(run, { tab: 'failures', job: job.id })} icon="arrow-right">
                  Why it failed
                </LinkButton>
              ) : null}
            </div>
            {tab === 'tests' ? (
              <section className="detail-section" aria-label="Tests">
                <LiveTests run={run} job={job.id} />
              </section>
            ) : tab === 'findings' ? (
              <section className="detail-section" aria-label="Findings">
                <FindingList findings={findings} />
              </section>
            ) : (
              <section className="detail-section" aria-label="Steps">
                <Steps job={job} drift={drift} onOpen={read} />
              </section>
            )}
          </div>
        )}
      </Cell>
    </aside>
  )
}
