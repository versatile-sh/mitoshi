import { duration, shortSha, usd } from '../../lib/format'
import type { RunView } from '../../model/types'
import { Icon, LinkButton, Meter, StatusIcon, Tip, statusLook } from '../../ui'
import { CopyForAI } from './CopyForAI'
import { overallPct } from './derive'

const Stat = ({
  label,
  tip,
  value,
  sub,
}: {
  label: string
  tip: string
  value: string
  sub?: string | undefined
}) => (
  <div className="stat">
    <dt>
      <Tip tip={tip}>{label}</Tip>
    </dt>
    <dd className="mono">
      {value}
      {sub ? <span className="stat-sub">{sub}</span> : null}
    </dd>
  </div>
)

export const RunHead = ({ view, drift }: { view: RunView; drift: number }) => {
  const { run, analysis } = view
  const running = run.status !== 'completed'
  const look = statusLook(run.status, run.conclusion)
  const t = analysis.totals
  const pct = overallPct(view)
  const all = view.jobs ?? []
  const done = all.filter((j) => j.status === 'completed').length
  const elapsed = view.elapsed_s + drift
  const eta = running ? Math.max(0, view.eta_s - drift) : 0

  return (
    <section className="run-head" aria-label="Run summary">
      <div className="run-id">
        <StatusIcon status={run.status} conclusion={run.conclusion} size={20} />
        <div className="run-id-text">
          <h1 className="run-h1">{run.title || run.workflow}</h1>
          <p className="run-sub">
            <span>{run.workflow}</span>
            {run.branch ? (
              <span className="chip">
                <Icon name="branch" size={12} />
                {run.branch}
              </span>
            ) : null}
            {run.sha ? (
              <span className="chip">
                <Icon name="commit" size={12} />
                {shortSha(run.sha)}
              </span>
            ) : null}
            {run.event ? <span>{run.event}</span> : null}
            <span className="mono">attempt {run.attempt}</span>
            <span className={`state tone-${look.tone}`}>{look.label}</span>
          </p>
        </div>
        <div className="run-actions">
          <CopyForAI analysis={analysis} />
          {run.url ? (
            <LinkButton href={run.url} icon="external" external>
              GitHub
            </LinkButton>
          ) : null}
        </div>
      </div>
      <div className="run-progress">
        <Meter
          value={pct}
          label={`Run ${Math.round(pct)}% done`}
          tone={running ? 'accent' : run.conclusion === 'success' ? 'ok' : 'danger'}
        />
        <span className="mono">{Math.round(pct)}%</span>
      </div>
      <dl className="stats">
        <Stat label="Elapsed" tip="Wall time since the run started" value={duration(elapsed)} />
        <Stat
          label={running ? 'ETA' : 'Finished'}
          tip="Estimated time left: the slowest running job against its history"
          value={running ? (eta > 0 ? duration(eta) : '–') : 'done'}
        />
        <Stat label="Jobs" tip="Jobs finished out of all jobs" value={`${done}/${all.length}`} />
        <Stat
          label="Runner time"
          tip="Sum of every job's duration: what the runners spent"
          value={duration(t.runner_s)}
        />
        <Stat label="Queue" tip="Sum of the time jobs waited for a runner" value={duration(t.queue_s)} />
        <Stat
          label="Cost"
          tip="Hosted runner minutes at the GitHub list price, so far"
          value={usd(t.cost_usd)}
        />
        <Stat
          label="Could save"
          tip="Wall time the findings could recover, without double counting the same job"
          value={t.saved_s ? duration(t.saved_s) : '–'}
          sub={t.saved_usd ? usd(t.saved_usd) : undefined}
        />
      </dl>
    </section>
  )
}
