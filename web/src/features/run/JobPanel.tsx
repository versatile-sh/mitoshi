import { poll, useSamplesQuery } from '../../api/api'
import { bytes, duration, pct, signedDuration } from '../../lib/format'
import type { JobView, RunView, StepView } from '../../model/types'
import { Badge, Cell, Icon, LinkButton, Meter, Note, ShareBar, StatusIcon, Tip } from '../../ui'
import { stepDuration } from './derive'
import { Footprint } from './Footprint'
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
    <span
      className={cls}
      title={`Median of ${t.n} earlier runs: ${duration(t.p50_s)}; p90 ${duration(t.p90_s)}`}
    >
      {t.verdict !== 'same' ? (
        <Icon name={t.verdict === 'worse' ? 'arrow-up' : 'arrow-down'} size={12} />
      ) : null}
      {signedDuration(t.delta_s)}
    </span>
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
}: {
  view: RunView
  job: JobView
  drift: number
  mode: string
}) => {
  const key = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt, job: job.id }
  const { currentData: samples } = useSamplesQuery(key, {
    skip: !view.has_samples || !job.footprint,
    ...poll(job.status === 'in_progress' && mode !== 'demo' ? 5000 : 0),
  })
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
      span="full"
      scroll
      title={job.name}
      meta={[`in ${view.run.workflow}`, ...where].join(' · ')}
      info="The steps of this job in order. Time is how long a step took, Share is its part of the job, and vs history compares it with the same step in earlier runs. Hover a step name to read the full command."
      menu={{
        data: { job: { id: job.id, name: job.name, status: job.status, conclusion: job.conclusion }, steps },
      }}
      actions={
        job.url ? (
          <LinkButton href={job.url} icon="external" external label="Open job on GitHub" />
        ) : undefined
      }
    >
      {steps.length === 0 ? (
        <Note icon="clock">{emptyNote(job)}</Note>
      ) : (
        <div className={`job-grid${showChart ? ' has-chart' : ''}`}>
          <div className="steps-box">
            <table
              className={`steps${running ? ' has-progress' : ''}${history ? ' has-history' : ''}${pressure ? ' has-pressure' : ''}`}
            >
              <thead>
                <tr>
                  <th scope="col">Step</th>
                  <th scope="col" className="col-num">
                    <Tip tip="Time the step took, or has taken so far" placement="below" align="end">
                      Time
                    </Tip>
                  </th>
                  <th scope="col" className="col-share">
                    <Tip tip="Share of the job's time spent in this step" placement="below" align="end">
                      Share
                    </Tip>
                  </th>
                  {running ? (
                    <th scope="col" className="col-prog">
                      Progress
                    </th>
                  ) : null}
                  {history ? (
                    <th scope="col" className="col-num col-hist">
                      <Tip
                        tip="Change against the median of the same step in earlier runs"
                        placement="below"
                        align="end"
                      >
                        vs history
                      </Tip>
                    </th>
                  ) : null}
                  {pressure ? (
                    <th scope="col" className="col-press">
                      <Tip
                        tip="The resource this step saturated: CPU p95 at 90% or more, memory at 90% or more or under pressure, disk wait at 20% or more"
                        placement="below"
                        align="end"
                      >
                        Pressure
                      </Tip>
                    </th>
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
                      <td>
                        <span className="step-name" title={label.full}>
                          <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
                          <i className={`kind-dot kind-${s.kind}`} title={s.kind} />
                          <span className="step-text">{label.text}</span>
                        </span>
                      </td>
                      <td className="col-num mono">
                        {s.status === 'pending' || skipped ? '–' : duration(stepDuration(s, drift))}
                      </td>
                      <td className="col-share">{skipped ? null : <ShareBar value={s.pct_of_job} />}</td>
                      {running ? (
                        <td className="col-prog">
                          <ProgressCell s={s} />
                        </td>
                      ) : null}
                      {history ? (
                        <td className="col-num col-hist">{skipped ? null : <TrendCell s={s} />}</td>
                      ) : null}
                      {pressure ? (
                        <td className="col-press">
                          {s.footprint?.saturation ? (
                            <Badge tone={satTone[s.footprint.saturation]}>{s.footprint.saturation}</Badge>
                          ) : s.footprint ? (
                            <span className="muted mono">cpu {pct(s.footprint.cpu_avg)}</span>
                          ) : (
                            <span className="muted">–</span>
                          )}
                        </td>
                      ) : null}
                    </tr>
                  )
                })}
              </tbody>
            </table>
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
        </div>
      )}
    </Cell>
  )
}
