import type { ReactNode } from 'react'
import { poll, useSamplesQuery } from '../../api/api'
import { bytes, duration, pct, signedDuration } from '../../lib/format'
import type { JobView, RunView, StepView, Mode } from '../../model/types'
import {
  Badge,
  Cell,
  Icon,
  LinkButton,
  Meter,
  Note,
  ShareBar,
  StatusIcon,
  Table,
  Td,
  Th,
  Tip,
  Tooltip,
} from '../../ui'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { runValues } from '../extensions/read'
import { stepDuration } from './derive'
import { Footprint } from './Footprint'
import { JobNotes } from './JobNotes'
import { notesOf, useRunAnnotationsQuery } from './runExtrasApi'
import { stepLabel } from '../../model/read'

const ProgressCell = ({ s }: { s: StepView }) => {
  const p = s.progress
  if (s.status !== 'in_progress') return null
  if (!p || p.level === 'indeterminate')
    return (
      <span className="prog">
        <Meter value={0} indeterminate label="Progress unknown" />
        <span className="prog-basis">no history yet</span>
      </span>
    )
  return (
    <span className="prog">
      <Meter value={p.pct} label={`${Math.round(p.pct)}% ${p.level}`} />
      <span className="prog-basis">
        <span className="mono">{Math.round(p.pct)}%</span> {p.level === 'measured' ? 'measured' : 'estimated'}
        {p.eta_s > 0 ? ` · ${duration(p.eta_s)} left` : ''}
      </span>
    </span>
  )
}

const TrendCell = ({ s }: { s: StepView }) => {
  const t = s.trend
  if (!t || t.verdict === 'unknown') return <span className="muted">–</span>
  const cls = t.verdict === 'worse' ? 'delta is-worse' : t.verdict === 'better' ? 'delta is-better' : 'delta'
  return (
    <Tip tip={`Median of ${t.n} earlier runs: ${duration(t.p50_s)}; p90 ${duration(t.p90_s)}`}>
      <span className={cls}>
        {t.verdict !== 'same' ? (
          <Icon name={t.verdict === 'worse' ? 'arrow-up' : 'arrow-down'} size={12} />
        ) : null}
        {signedDuration(t.delta_s)}
      </span>
    </Tip>
  )
}

const satTone = { cpu: 'danger', memory: 'danger', io: 'warn' } as const

const emptyNote = (job: JobView): string => {
  if (job.conclusion === 'skipped') return 'This job was skipped, so it has no steps.'
  if (job.status !== 'completed' && !job.started_at)
    return 'This job is waiting for a runner. Its steps appear when it starts.'
  return 'GitHub reported no steps for this job.'
}

export const JobPanel = ({
  view,
  job,
  drift,
  mode,
  toggle,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: Mode
  toggle?: ReactNode
}) => {
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt, job: job.id }
  const { currentData: samples } = useSamplesQuery(key, {
    skip: !view.has_samples || !job.footprint,
    ...poll(job.status === 'in_progress' && mode !== 'demo' ? 5000 : 0),
  })
  const { currentData: all } = useRunAnnotationsQuery(
    { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt },
    { skip: view.run.provider !== 'github' },
  )
  const notes = notesOf(all, job.id)?.annotations ?? []
  const steps = job.step_views ?? []
  const fp = job.footprint
  const showChart = view.has_samples && Boolean(fp)
  const running = steps.some((s) => s.status === 'in_progress')
  const history = steps.some((s) => s.trend && s.trend.verdict !== 'unknown')
  const pressure = steps.some((s) => s.footprint)
  const where = [job.runner_name || job.os, job.queue_s ? `queued ${duration(job.queue_s)}` : ''].filter(
    Boolean,
  )
  return (
    <Cell
      id="job"
      size="fill"
      title={job.name}
      meta={[`in ${view.run.workflow}`, ...where].join(' · ')}
      info="The steps of this job in order. Time is how long a step took, Share is its part of the job, and vs history compares it with the same step in earlier runs. Hover a step name to read the full command."
      menu={{
        data: { job: { id: job.id, name: job.name, status: job.status, conclusion: job.conclusion }, steps },
      }}
      actions={
        <>
          {toggle}
          <ExtensionLinks
            on="job"
            values={{ ...runValues(view.run), job_id: job.id, job: job.name, runner: job.runner_name }}
          />
          {job.url ? <LinkButton href={job.url} icon="external" external label="Open job on GitHub" /> : null}
        </>
      }
    >
      {steps.length === 0 ? (
        <Note icon="clock">{emptyNote(job)}</Note>
      ) : (
        <div className={`job-grid${showChart ? ' has-chart' : ''}`}>
          <div
            className={[
              'steps-box',
              running ? 'has-prog' : '',
              history ? 'has-hist' : '',
              pressure ? 'has-press' : '',
            ]
              .filter(Boolean)
              .join(' ')}
          >
            <Table label="Steps" bleed={false} stack sticky className="job-steps">
              <thead>
                <tr>
                  <Th className="col-main">Step</Th>
                  <Th num className="col-figure" tip="Time the step took, or has taken so far">
                    Time
                  </Th>
                  <Th className="col-share" tip="Share of the job's time spent in this step">
                    Share
                  </Th>
                  {running ? <Th className="col-prog">Progress</Th> : null}
                  {history ? (
                    <Th
                      num
                      className="col-hist"
                      tip="Change against the median of the same step in earlier runs"
                    >
                      vs history
                    </Th>
                  ) : null}
                  {pressure ? (
                    <Th
                      className="col-press"
                      tip="The resource this step saturated: CPU p95 at 90% or more, memory at 90% or more or under pressure, disk wait at 20% or more"
                    >
                      Pressure
                    </Th>
                  ) : null}
                </tr>
              </thead>
              <tbody>
                {steps.map((s) => {
                  const skipped = s.conclusion === 'skipped'
                  const label = stepLabel(s.name)
                  return (
                    <tr
                      key={s.number}
                      className={
                        s.status === 'in_progress' ? 'is-running' : skipped ? 'is-skipped' : undefined
                      }
                    >
                      <Td className="col-main">
                        <Tooltip title={label.full} description={s.kind}>
                          {(bind) => (
                            <span {...bind} className="step-name">
                              <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
                              <i className={`kind-dot kind-${s.kind}`} />
                              <span className="step-text">{label.text}</span>
                            </span>
                          )}
                        </Tooltip>
                      </Td>
                      <Td label="Time" className="col-num col-figure mono">
                        {s.status === 'pending' || skipped ? '–' : duration(stepDuration(s, drift))}
                      </Td>
                      <Td label="Share" className="col-share">
                        {skipped ? null : <ShareBar value={s.pct_of_job} />}
                      </Td>
                      {running ? (
                        <Td label="Progress" className="col-prog">
                          <ProgressCell s={s} />
                        </Td>
                      ) : null}
                      {history ? (
                        <Td label="vs history" className="col-num col-hist">
                          {skipped ? null : <TrendCell s={s} />}
                        </Td>
                      ) : null}
                      {pressure ? (
                        <Td label="Pressure" className="col-press">
                          {s.footprint?.saturation ? (
                            <Badge tone={satTone[s.footprint.saturation]}>{s.footprint.saturation}</Badge>
                          ) : s.footprint ? (
                            <span className="muted mono">cpu {pct(s.footprint.cpu_avg)}</span>
                          ) : (
                            <span className="muted">–</span>
                          )}
                        </Td>
                      ) : null}
                    </tr>
                  )
                })}
              </tbody>
            </Table>
          </div>
          {showChart && fp ? (
            <div className="footprint">
              <dl className="fp-stats">
                <div>
                  <dt>
                    <Icon name="cpu" size={14} /> CPU avg / p95
                  </dt>
                  <dd className="mono">
                    {pct(fp.cpu_avg)} / {pct(fp.cpu_p95)}
                  </dd>
                </div>
                <div>
                  <dt>
                    <Icon name="memory" size={14} /> Memory peak
                  </dt>
                  <dd className="mono">
                    {bytes(fp.mem_peak)} <span className="muted">{pct(fp.mem_peak_pct)}</span>
                  </dd>
                </div>
                <div>
                  <dt>
                    <Icon name="disk" size={14} /> Disk I/O wait
                  </dt>
                  <dd className="mono">{pct(fp.iowait_avg, 1)}</dd>
                </div>
                <div>
                  <dt>
                    <Tip tip="Share of time tasks waited for CPU, memory or disk">Pressure peak</Tip>
                  </dt>
                  <dd className="mono">
                    {pct(fp.psi_cpu_max)} · {pct(fp.psi_mem_max)} · {pct(fp.psi_io_max)}
                  </dd>
                </div>
              </dl>
              <Footprint samples={samples ?? []} steps={steps} hasSampler={view.has_samples} />
            </div>
          ) : null}
          {notes.length > 0 ? <JobNotes notes={notes} /> : null}
        </div>
      )}
    </Cell>
  )
}
