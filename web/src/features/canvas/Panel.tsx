import { duration, bytes, metric, pct, signedDuration } from '../../lib/format'
import { runHref } from '../../app/route'
import type { Finding, JobView, RunView, StepView } from '../../model/types'
import { Badge, Button, Empty, LinkButton, Meter, Segmented, SeverityBadge, StatusIcon } from '../../ui'
import { stepDuration } from '../run/derive'
import { satHint, satLabel } from './Block'
import { stepMetrics, type ProfileTab } from './profile'
import { ProfileBody, ProfileTabs } from './ProfileView'
import { stepLabel } from '../../model/read'
import type { NodeStats } from './stats'
import type { GraphNode, StepProfile } from './types'

export type PanelTab = 'overview' | 'findings'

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
            {f.provisional ? <Badge tone="neutral">provisional</Badge> : null}
          </span>
          <span className="cv-find-title">{f.title}</span>
          {f.vs ? <span className="muted cv-find-action">{f.vs}</span> : null}
          {Object.keys(f.evidence).length > 0 ? (
            <dl className="cv-evidence">
              {Object.entries(f.evidence).map(([k, m]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd className="mono">{metric(m)}</dd>
                </div>
              ))}
            </dl>
          ) : null}
          {f.action.text ? <span className="muted cv-find-action">{f.action.text}</span> : null}
        </li>
      ))}
    </ul>
  )

const PanelTabs = ({ tab, onTab, count }: { tab: PanelTab; onTab: (t: PanelTab) => void; count: number }) => (
  <Segmented<PanelTab>
    label="Panel view"
    value={tab}
    onChange={onTab}
    options={[
      { value: 'overview', label: 'Overview' },
      { value: 'findings', label: count > 0 ? `Findings ${count}` : 'Findings' },
    ]}
  />
)

const SatBadge = ({ stats }: { stats: NodeStats }) =>
  stats.saturation ? (
    <Badge tone="warn" title={satHint[stats.saturation]}>
      {satLabel[stats.saturation]}
    </Badge>
  ) : null

const Steps = ({ job, drift, onStep }: { job: JobView; drift: number; onStep: (n: number) => void }) => {
  const steps = job.step_views ?? []
  if (steps.length === 0) return <p className="muted cv-none">No steps reported yet.</p>
  return (
    <ol className="cv-steps">
      {steps.map((s) => {
        const running = s.status === 'in_progress'
        const p = s.progress
        const m = stepMetrics(s)
        return (
          <li key={s.number} className={running ? 'is-running' : undefined}>
            <button type="button" className="cv-step-btn" onClick={() => onStep(s.number)}>
              <StatusIcon status={s.status} conclusion={s.conclusion} size={14} />
              <span className="cv-step-name">{stepLabel(s.name).text}</span>
              <span className="mono cv-step-dur">
                {s.status === 'pending' ? '–' : duration(stepDuration(s, drift))}
              </span>
              {m.sampled ? (
                <span className="cv-step-meta mono muted">
                  {m.cpu !== null ? `cpu ${Math.round(m.cpu)}` : ''}
                  {m.mem !== null ? ` · mem ${Math.round(m.mem)}` : ''}
                  {m.diskRead + m.diskWrite > 0
                    ? ` · ${bytes(m.diskRead)} read ${bytes(m.diskWrite)} written`
                    : ''}
                </span>
              ) : null}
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
            </button>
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
      <dt>Memory {stats.mem_kind === 'avg' ? 'avg' : 'peak'}</dt>
      <dd className="mono">
        {pct(stats.mem_pct)}
        {job?.footprint ? <span className="muted"> {bytes(job.footprint.mem_peak)} peak</span> : null}
      </dd>
    </div>
    {stats.disk_read + stats.disk_write > 0 ? (
      <>
        <div>
          <dt>Disk read</dt>
          <dd className="mono">{bytes(stats.disk_read)}</dd>
        </div>
        <div>
          <dt>Disk written</dt>
          <dd className="mono">{bytes(stats.disk_write)}</dd>
        </div>
      </>
    ) : null}
    {stats.saturation ? (
      <div>
        <dt>Saturation</dt>
        <dd>
          <SatBadge stats={stats} />
        </dd>
      </div>
    ) : null}
  </dl>
)

export type NodePanelProps = {
  view: RunView
  node: GraphNode
  job: JobView | null
  stats: NodeStats
  findings: Finding[]
  drift: number
  tab: PanelTab
  onTab: (t: PanelTab) => void
  onStep: (n: number) => void
}

export const NodePanel = ({
  view,
  node,
  job,
  stats,
  findings,
  drift,
  tab,
  onTab,
  onStep,
}: NodePanelProps) => {
  const jobId = node.job_ids[0]
  const run = { repo: view.run.repo, id: view.run.id, attempt: view.run.attempt }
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
        {jobId === undefined ? null : (
          <>
            <LinkButton href={runHref(run, { tab: 'jobs', job: jobId, pane: 'logs' })}>Logs</LinkButton>
            <LinkButton href={runHref(run, { tab: 'failures', job: jobId })}>Diagnosis</LinkButton>
          </>
        )}
      </div>
      <PanelTabs tab={tab} onTab={onTab} count={findings.length} />
      {tab === 'findings' ? (
        <section className="cv-section" aria-label="Findings">
          <FindingList findings={findings} />
        </section>
      ) : (
        <section className="cv-section" aria-label="Steps">
          <h4>Steps</h4>
          {job ? (
            <Steps job={job} drift={drift} onStep={onStep} />
          ) : (
            <p className="muted cv-none">Job details are not loaded.</p>
          )}
        </section>
      )}
    </>
  )
}

export type StepPanelProps = {
  jobName: string
  step: StepView
  stats: NodeStats
  findings: Finding[]
  profile: StepProfile | null
  tab: PanelTab
  onTab: (t: PanelTab) => void
  profileTab: ProfileTab
  onProfileTab: (t: ProfileTab) => void
  onBack: () => void
}

export const StepPanel = ({
  jobName,
  step,
  stats,
  findings,
  profile,
  tab,
  onTab,
  profileTab,
  onProfileTab,
  onBack,
}: StepPanelProps) => {
  const trend = step.trend
  return (
    <>
      <header className="cv-panel-head">
        <StatusIcon status={stats.status} conclusion={stats.conclusion} size={18} />
        <div className="cv-panel-title">
          <h3 title={step.name}>{stepLabel(step.name).text}</h3>
          <span className="muted mono">
            step {step.number} of {jobName}
          </span>
        </div>
        <Button variant="ghost" icon="arrow-left" onClick={onBack} aria-label={`Back to ${jobName}`} />
      </header>
      <dl className="cv-facts">
        <div>
          <dt>Wall</dt>
          <dd className="mono">{duration(stats.duration_s)}</dd>
        </div>
        <div>
          <dt>Of the job</dt>
          <dd className="mono">{pct(stats.share)}</dd>
        </div>
        <div>
          <dt>CPU avg</dt>
          <dd className="mono">{pct(stats.cpu_avg)}</dd>
        </div>
        <div>
          <dt>Memory {stats.mem_kind === 'avg' ? 'avg' : 'peak'}</dt>
          <dd className="mono">{pct(stats.mem_pct)}</dd>
        </div>
        {stats.disk_read + stats.disk_write > 0 ? (
          <>
            <div>
              <dt>Disk read</dt>
              <dd className="mono">{bytes(stats.disk_read)}</dd>
            </div>
            <div>
              <dt>Disk written</dt>
              <dd className="mono">{bytes(stats.disk_write)}</dd>
            </div>
          </>
        ) : null}
        {trend && trend.verdict !== 'unknown' ? (
          <div>
            <dt>Vs median of {trend.n}</dt>
            <dd className="mono">
              {signedDuration(trend.delta_s)}
              <span className="muted"> {trend.verdict}</span>
            </dd>
          </div>
        ) : null}
        {stats.saturation ? (
          <div>
            <dt>Saturation</dt>
            <dd>
              <SatBadge stats={stats} />
            </dd>
          </div>
        ) : null}
      </dl>
      <PanelTabs tab={tab} onTab={onTab} count={findings.length} />
      {tab === 'findings' ? (
        <section className="cv-section" aria-label="Findings">
          <FindingList findings={findings} />
        </section>
      ) : profile ? (
        <section className="cv-section" aria-label="Profile">
          <div className="cv-section-head">
            <h4>Profile</h4>
            <ProfileTabs profile={profile} tab={profileTab} onTab={onProfileTab} />
          </div>
          <div className="cv-profile-full">
            <ProfileBody profile={profile} tab={profileTab} wall={stats.duration_s} limit={false} wide />
          </div>
        </section>
      ) : (
        <p className="muted cv-none">
          No task or process profile for this step. The step profiler reports packages, tests and the
          processes that burned CPU; this step reported none.
        </p>
      )}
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
    Click a job to open its steps on the canvas, then a step to see how long each task took. Click a stacked
    node to expand its matrix.
  </Empty>
)
