import { useSamplesQuery } from '../../api/api'
import { bytes, duration, pct, signedDuration } from '../../lib/format'
import type { JobView, RunView, StepView } from '../../model/types'
import { Badge, Cell, Icon, LinkButton, Meter, StatusIcon, Tip } from '../../ui'
import { stepDuration } from './derive'
import { Footprint } from './Footprint'

const ProgressCell = ({ s }: { s: StepView }) => {
  const p = s.progress
  if (s.status === 'completed') return <span className="muted mono">done</span>
  if (s.status !== 'in_progress') return <span className="muted">–</span>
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
        <span className="mono">{Math.round(p.pct)}%</span> {p.level === 'measured' ? 'measured' : 'estimated'}{' '}
        · {p.basis}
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

export const JobPanel = ({
  view,
  job,
  drift,
  mode,
}: {
  view: RunView
  job: JobView
  drift: number
  mode: string
}) => {
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt, job: job.id }
  const { data: samples } = useSamplesQuery(key, {
    skip: !view.has_samples,
    pollingInterval: job.status === 'in_progress' && mode !== 'demo' ? 5000 : 0,
  })
  const steps = job.step_views ?? []
  const fp = job.footprint
  return (
    <Cell
      id="job"
      span="full"
      title={job.name}
      meta={`${job.runner_name || job.os || ''}${job.queue_s ? ` · queued ${duration(job.queue_s)}` : ''}`}
      actions={
        job.url ? (
          <LinkButton href={job.url} icon="external" external label="Open job on GitHub" />
        ) : undefined
      }
    >
      <div className="job-grid">
        <div className="table-wrap steps-wrap">
          <table className="steps">
            <thead>
              <tr>
                <th scope="col">Step</th>
                <th scope="col" className="col-num">
                  <Tip tip="Time the step took, or has taken so far">Time</Tip>
                </th>
                <th scope="col">
                  <Tip tip="Share of the job's time spent in this step">Share</Tip>
                </th>
                <th scope="col">
                  <Tip tip="Measured from the test runner when available, otherwise estimated from the step's history">
                    Progress
                  </Tip>
                </th>
                <th scope="col" className="col-num">
                  <Tip tip="Change against the median of the same step in earlier runs">vs history</Tip>
                </th>
                <th scope="col">
                  <Tip tip="Resource the step saturated: CPU p95 ≥ 90%, memory ≥ 90% or pressure, I/O wait ≥ 20%">
                    Pressure
                  </Tip>
                </th>
              </tr>
            </thead>
            <tbody>
              {steps.map((s) => (
                <tr key={s.number} className={s.status === 'in_progress' ? 'is-running' : undefined}>
                  <td>
                    <span className="step-name">
                      <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
                      <i className={`kind-dot kind-${s.kind}`} title={s.kind} />
                      <span>{s.name}</span>
                    </span>
                  </td>
                  <td className="col-num mono">
                    {s.status === 'pending' ? '–' : duration(stepDuration(s, drift))}
                  </td>
                  <td className="col-share">
                    <span className="share">
                      <span className="share-bar" style={{ inlineSize: `${Math.min(100, s.pct_of_job)}%` }} />
                      <span className="mono muted">{s.pct_of_job ? pct(s.pct_of_job) : ''}</span>
                    </span>
                  </td>
                  <td className="col-prog">
                    <ProgressCell s={s} />
                  </td>
                  <td className="col-num">
                    <TrendCell s={s} />
                  </td>
                  <td>
                    {s.footprint?.saturation ? (
                      <Badge tone={satTone[s.footprint.saturation]}>{s.footprint.saturation}</Badge>
                    ) : s.footprint ? (
                      <span className="muted mono">cpu {pct(s.footprint.cpu_avg)}</span>
                    ) : (
                      <span className="muted">–</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="footprint">
          {fp ? (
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
                  <Icon name="disk" size={14} /> I/O wait avg
                </dt>
                <dd className="mono">{pct(fp.iowait_avg, 1)}</dd>
              </div>
              <div>
                <dt>
                  <Tip tip="Linux pressure stall: share of time tasks waited for CPU, memory or I/O">
                    Pressure max
                  </Tip>
                </dt>
                <dd className="mono">
                  {pct(fp.psi_cpu_max)} · {pct(fp.psi_mem_max)} · {pct(fp.psi_io_max)}
                </dd>
              </div>
            </dl>
          ) : null}
          <Footprint samples={samples ?? []} steps={steps} hasSampler={view.has_samples} />
        </div>
      </div>
    </Cell>
  )
}
