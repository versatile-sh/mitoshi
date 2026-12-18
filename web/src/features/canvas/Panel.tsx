import { duration, bytes, pct } from '../../lib/format'
import { href } from '../../app/route'
import type { Finding, JobView, RunView } from '../../model/types'
import { Badge, Empty, LinkButton, Meter, SeverityBadge, StatusIcon } from '../../ui'
import { stepDuration } from '../run/derive'
import type { NodeStats } from './stats'
import type { GraphNode } from './types'

const FindingList = ({ findings }: { findings: Finding[] }) =>
  findings.length === 0 ? (
    <p className="muted cv-none">No findings for this node.</p>
  ) : (
    <ul className="cv-findings">
      {findings.map((f) => (
        <li key={f.id}>
          <span className="cv-find-head">
            <SeverityBadge severity={f.severity} />
            <span className="mono muted">{f.detector}</span>
          </span>
          <span className="cv-find-title">{f.title}</span>
          {f.action.text ? <span className="muted cv-find-action">{f.action.text}</span> : null}
        </li>
      ))}
    </ul>
  )

const Steps = ({ job, drift }: { job: JobView; drift: number }) => {
  const steps = job.step_views ?? []
  if (steps.length === 0) return <p className="muted cv-none">No steps reported yet.</p>
  return (
    <ol className="cv-steps">
      {steps.map((s) => {
        const running = s.status === 'in_progress'
        const p = s.progress
        return (
          <li key={s.number} className={running ? 'is-running' : undefined}>
            <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
            <span className="cv-step-name">{s.name}</span>
            <span className="mono cv-step-dur">
              {s.status === 'pending' ? '–' : duration(stepDuration(s, drift))}
            </span>
            {running ? (
              <span className="cv-step-prog">
                {p && p.level !== 'indeterminate' ? (
                  <>
                    <Meter value={p.pct} label={`${Math.round(p.pct)}% ${p.level}`} />
                    <span className="mono">{Math.round(p.pct)}%</span>
                  </>
                ) : (
                  <Meter value={0} indeterminate label="Progress unknown" />
                )}
              </span>
            ) : s.pct_of_job > 0 ? (
              <span className="cv-step-share" aria-hidden>
                <span style={{ inlineSize: `${Math.min(100, s.pct_of_job)}%` }} />
              </span>
            ) : null}
          </li>
        )
      })}
    </ol>
  )
}

const Facts = ({ stats, job }: { stats: NodeStats; job: JobView | null }) => (
  <dl className="cv-facts">
    <div>
      <dt>Wall</dt>
      <dd className="mono">{duration(stats.duration_s)}</dd>
    </div>
    <div>
      <dt>Queued</dt>
      <dd className="mono">{duration(stats.queue_s)}</dd>
    </div>
    <div>
      <dt>CPU avg</dt>
      <dd className="mono">{pct(stats.cpu_avg)}</dd>
    </div>
    <div>
      <dt>Memory peak</dt>
      <dd className="mono">
        {pct(stats.mem_peak_pct)}
        {job?.footprint ? <span className="muted"> {bytes(job.footprint.mem_peak)}</span> : null}
      </dd>
    </div>
  </dl>
)

export type NodePanelProps = {
  view: RunView
  node: GraphNode
  job: JobView | null
  stats: NodeStats
  findings: Finding[]
  drift: number
}

export const NodePanel = ({ view, node, job, stats, findings, drift }: NodePanelProps) => {
  const base = href({ name: 'run', repo: view.run.repo, id: view.run.id, attempt: view.run.attempt })
  const jobId = node.job_ids[0]
  return (
    <>
      <header className="cv-panel-head">
        <StatusIcon status={stats.status} conclusion={stats.conclusion} size={18} />
        <div className="cv-panel-title">
          <h3>{job?.name ?? node.label}</h3>
          <span className="muted mono">{job?.runner_name || job?.os || node.lane}</span>
        </div>
        {job?.url ? <LinkButton href={job.url} icon="external" external label="Open job on GitHub" /> : null}
      </header>
      <Facts stats={stats} job={job} />
      <div className="cv-links">
        <LinkButton href={`${base}/logs?job=${jobId ?? ''}`}>Logs</LinkButton>
        <LinkButton href={`${base}/diagnosis?job=${jobId ?? ''}`}>Diagnosis</LinkButton>
      </div>
      <section className="cv-section" aria-label="Steps">
        <h4>Steps</h4>
        {job ? (
          <Steps job={job} drift={drift} />
        ) : (
          <p className="muted cv-none">Job details are not loaded.</p>
        )}
      </section>
      <section className="cv-section" aria-label="Findings">
        <h4>Findings {findings.length ? <span className="mono muted">{findings.length}</span> : null}</h4>
        <FindingList findings={findings} />
      </section>
    </>
  )
}

export type GroupMember = { node: GraphNode; stats: NodeStats }

export type GroupPanelProps = {
  group: string
  stats: NodeStats
  members: GroupMember[]
  findings: Finding[]
  onSelect: (id: string) => void
}

export const GroupPanel = ({ group, stats, members, findings, onSelect }: GroupPanelProps) => (
  <>
    <header className="cv-panel-head">
      <StatusIcon status={stats.status} conclusion={stats.conclusion} size={18} />
      <div className="cv-panel-title">
        <h3>{group}</h3>
        <span className="muted mono">
          {members.length} jobs · slowest {duration(stats.duration_s)}
        </span>
      </div>
    </header>
    <Facts stats={stats} job={null} />
    <section className="cv-section" aria-label="Matrix jobs">
      <h4>Jobs</h4>
      <ul className="cv-members">
        {members.map((m) => (
          <li key={m.node.id}>
            <button type="button" className="cv-member" onClick={() => onSelect(m.node.id)}>
              <StatusIcon status={m.stats.status} conclusion={m.stats.conclusion} size={14} />
              <span>{m.node.label}</span>
              <span className="mono muted">{duration(m.stats.duration_s)}</span>
              {m.stats.findings > 0 ? <Badge tone="warn">{m.stats.findings}</Badge> : null}
            </button>
          </li>
        ))}
      </ul>
    </section>
    <section className="cv-section" aria-label="Findings">
      <h4>Findings {findings.length ? <span className="mono muted">{findings.length}</span> : null}</h4>
      <FindingList findings={findings} />
    </section>
  </>
)

export const IdlePanel = () => (
  <Empty title="Select a node">
    Pick a job to see its steps and findings. Click a stacked node to expand its matrix.
  </Empty>
)
