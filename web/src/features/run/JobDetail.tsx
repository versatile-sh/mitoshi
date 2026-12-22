import { useState } from 'react'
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
  RouteLink,
  Segmented,
  SeverityBadge,
  ShareBar,
  StatusIcon,
  Tip,
  Tooltip,
} from '../../ui'
import { LiveTests, useRunningCount } from '../livetests/LiveTests'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { stepDuration } from './derive'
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

const Steps = ({ view, job, drift }: { view: RunView; job: JobView; drift: number }) => {
  const steps = job.step_views ?? []
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  if (steps.length === 0) return <Empty title="No steps reported yet" />
  return (
    <ol className="detail-steps">
      {steps.map((s) => {
        const running = s.status === 'in_progress'
        const m = stepMetrics(s)
        const label = stepLabel(s.name)
        return (
          <li key={s.number} className={running ? 'is-running' : undefined}>
            <Tooltip title={label.full} description="Open its log">
              {(bind) => (
                <RouteLink
                  {...bind}
                  className="detail-step"
                  to={runHref(run, { tab: 'jobs', job: job.id, step: s.number, pane: 'logs' })}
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
                </RouteLink>
              )}
            </Tooltip>
          </li>
        )
      })}
    </ol>
  )
}

export type JobDetailProps = {
  view: RunView
  job: JobView
  drift: number
  onClose: () => void
}

/** The side panel of one job: wall, queue, CPU and memory, links to its log and diagnosis, then its steps or findings. */
export const JobDetail = ({ view, job, drift, onClose }: JobDetailProps) => {
  const [tab, setTab] = useState<DetailTab>('steps')
  const facts = jobFacts(job, drift)
  const findings = findingsOfJob(view.analysis.findings ?? [], job)
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
  const running = useRunningCount(run, job.id)
  return (
    <aside className="job-detail" id="job-detail" aria-label={`Details of ${job.name}`} ref={reveal}>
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
            <div className="detail-links">
              <LinkButton href={runHref(run, { tab: 'jobs', job: job.id, pane: 'logs' })}>Logs</LinkButton>
              <LinkButton href={runHref(run, { tab: 'failures', job: job.id })}>Diagnosis</LinkButton>
            </div>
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
              <Steps view={view} job={job} drift={drift} />
            </section>
          )}
        </div>
      </Cell>
    </aside>
  )
}
