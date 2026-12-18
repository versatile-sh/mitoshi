import { bytes, duration, pct } from '../../lib/format'
import { Segmented, StatusIcon } from '../../ui'
import { place } from './Block'
import { PROC_CAP, PROFILE_BAR, PROFILE_ROW, TASK_CAP, taskStatus, tabOf, type ProfileTab } from './profile'
import type { ProcRow, Rect, StepProfile, TaskKind, TaskRow } from './types'

const TOP = 5

const taskTime = (s: number): string => {
  if (s < 1) return `${Math.round(s * 1000)} ms`
  if (s < 10) return `${s.toFixed(1)} s`
  return duration(s)
}

const kindLabel: Record<TaskKind, string> = { package: 'pkg', test: 'test', target: 'target' }
const kindNoun: Record<TaskKind, string> = { package: 'packages', test: 'tests', target: 'targets' }

const noun = (tasks: TaskRow[]): string => {
  const kinds = new Set(tasks.map((t) => t.kind))
  const only = [...kinds][0]
  return kinds.size === 1 && only ? kindNoun[only] : 'tasks'
}

const swatch = (i: number): string => (i < TOP ? `s${i + 1}` : 'so')

type Seg = { key: string; name: string; cpu_s: number; share: number; cls: string }

const segments = (procs: ProcRow[]): Seg[] => {
  const total = procs.reduce((n, p) => n + p.cpu_s, 0)
  const share = (v: number): number => (total > 0 ? (v / total) * 100 : 0)
  const segs: Seg[] = procs.slice(0, TOP).map((p, i) => ({
    key: `${p.name}:${i}`,
    name: p.name,
    cpu_s: p.cpu_s,
    share: share(p.cpu_s),
    cls: swatch(i),
  }))
  const rest = procs.slice(TOP)
  if (rest.length > 0) {
    const sum = rest.reduce((n, p) => n + p.cpu_s, 0)
    segs.push({ key: 'other', name: `other (${rest.length})`, cpu_s: sum, share: share(sum), cls: 'so' })
  }
  return segs
}

export const procFoot = (procs: ProcRow[], wall: number, limit: number | null): string => {
  const total = procs.reduce((n, p) => n + p.cpu_s, 0)
  const parts = [`Σ ${total.toFixed(1)} cpu-s`]
  if (wall > 0) parts.push(`${(total / wall).toFixed(1)} cores busy on average`)
  if (limit !== null && procs.length > limit) parts.push(`+${procs.length - limit} more in the panel`)
  return parts.join(' · ')
}

export const taskFoot = (tasks: TaskRow[], wall: number, limit: number | null): string => {
  const sum = tasks.reduce((n, t) => n + t.duration_s, 0)
  const parts = [`Σ ${taskTime(sum)} over ${tasks.length} ${noun(tasks)}`]
  if (wall > 0 && sum > wall * 1.1) parts.push(`${(sum / wall).toFixed(1)}× the step, they run in parallel`)
  if (limit !== null && tasks.length > limit) parts.push(`+${tasks.length - limit} more in the panel`)
  return parts.join(' · ')
}

export const ProcessView = ({
  procs,
  limit,
  wide = false,
}: {
  procs: ProcRow[]
  limit: number | null
  wide?: boolean
}) => {
  const segs = segments(procs)
  const shown = limit === null ? procs : procs.slice(0, limit)
  const total = procs.reduce((n, p) => n + p.cpu_s, 0)
  return (
    <>
      <div
        className="cv-stack"
        role="img"
        aria-label={`CPU seconds by process: ${segs.map((s) => `${s.name} ${Math.round(s.share)}%`).join(', ')}`}
      >
        {segs.map((s) => (
          <span
            key={s.key}
            className={`cv-seg ${s.cls}`}
            style={{ flexGrow: Math.max(s.cpu_s, 0.001) }}
            title={`${s.name}: ${s.cpu_s.toFixed(1)} cpu-s, ${Math.round(s.share)}%`}
          />
        ))}
      </div>
      <ul className={`cv-ptable${wide ? ' is-wide' : ''}`} aria-label="Processes by CPU time">
        {shown.map((p, i) => (
          <li key={`${p.name}:${i}`} title={p.cmd_short || p.name}>
            <i className={`cv-swatch ${swatch(i)}`} aria-hidden />
            <span className="cv-pname">
              <strong>{p.name}</strong>
              {p.cmd_short ? <span className="muted mono">{p.cmd_short}</span> : null}
            </span>
            <span className="cv-pmetrics mono">
              <span>{p.cpu_s.toFixed(1)} s</span>
              <span>{pct(p.cpu_share_pct || (total > 0 ? (p.cpu_s / total) * 100 : 0), 0)}</span>
              <span title="Peak resident memory">
                {wide ? 'rss ' : ''}
                {bytes(p.rss_peak)}
              </span>
              {wide ? (
                <span title="Read and written">
                  io {bytes(p.io_read)} / {bytes(p.io_write)}
                </span>
              ) : null}
            </span>
          </li>
        ))}
      </ul>
    </>
  )
}

export const TaskView = ({
  tasks,
  wall,
  limit,
}: {
  tasks: TaskRow[]
  wall: number
  limit: number | null
}) => {
  const shown = limit === null ? tasks : tasks.slice(0, limit)
  return (
    <ul className="cv-tasks" aria-label="Tasks by duration">
      {shown.map((t, i) => {
        const w = wall > 0 ? Math.min(100, (t.duration_s / wall) * 100) : 0
        const st = taskStatus(t)
        const bad = st.conclusion === 'failure' || st.conclusion === 'timed_out'
        return (
          <li key={`${t.name}:${i}`} className={bad ? 'is-failed' : undefined}>
            <span className={`cv-kind k-${t.kind}`}>{kindLabel[t.kind]}</span>
            <span
              className="cv-flame"
              title={`${t.name}: ${taskTime(t.duration_s)}${wall > 0 ? `, ${Math.round(w)}% of the step` : ''}`}
            >
              <span className="cv-flame-fill" style={{ inlineSize: `${Math.max(1, w)}%` }} />
              <span className="cv-flame-name mono">{t.name}</span>
            </span>
            <span className="mono cv-tdur">{taskTime(t.duration_s)}</span>
            {bad || st.status === 'in_progress' ? (
              <StatusIcon status={st.status} conclusion={st.conclusion} size={12} />
            ) : (
              <span />
            )}
          </li>
        )
      })}
    </ul>
  )
}

export type ProfileBodyProps = {
  profile: StepProfile
  tab: ProfileTab
  wall: number
  limit: boolean
  wide?: boolean
}

export const ProfileBody = ({ profile, tab, wall, limit, wide = false }: ProfileBodyProps) => {
  const active = tabOf(profile, tab)
  const taskLimit = limit ? TASK_CAP : null
  const procLimit = limit ? PROC_CAP : null
  return active === 'tasks' ? (
    <>
      <TaskView tasks={profile.tasks} wall={wall} limit={taskLimit} />
      <p className="cv-foot mono">{taskFoot(profile.tasks, wall, taskLimit)}</p>
    </>
  ) : (
    <>
      <ProcessView procs={profile.procs} limit={procLimit} wide={wide} />
      <p className="cv-foot mono">{procFoot(profile.procs, wall, procLimit)}</p>
    </>
  )
}

export const ProfileTabs = ({
  profile,
  tab,
  onTab,
}: {
  profile: StepProfile
  tab: ProfileTab
  onTab: (t: ProfileTab) => void
}) => {
  const active = tabOf(profile, tab)
  if (profile.tasks.length > 0 && profile.procs.length > 0)
    return (
      <Segmented<ProfileTab>
        label="Profile view"
        value={active}
        onChange={onTab}
        options={[
          { value: 'tasks', label: 'Tasks' },
          { value: 'procs', label: 'Processes' },
        ]}
      />
    )
  return <span className="cv-caps">{active === 'tasks' ? 'Tasks' : 'Processes'}</span>
}

export type ProfileCardProps = {
  rect: Rect
  title: string
  profile: StepProfile
  tab: ProfileTab
  wall: number
  onTab: (t: ProfileTab) => void
}

export const ProfileCard = ({ rect, title, profile, tab, wall, onTab }: ProfileCardProps) => (
  <section
    className="cv-profile"
    data-cv-ui
    aria-label={`Profile of ${title}`}
    style={{
      ...place(rect),
      ['--cv-row' as string]: `${PROFILE_ROW}px`,
      ['--cv-bar' as string]: `${PROFILE_BAR}px`,
    }}
  >
    <header className="cv-profile-head">
      <span className="cv-caps">Profile</span>
      <ProfileTabs profile={profile} tab={tab} onTab={onTab} />
    </header>
    <div className="cv-profile-body">
      <ProfileBody profile={profile} tab={tab} wall={wall} limit />
    </div>
  </section>
)
