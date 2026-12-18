import { duration } from '../../lib/format'
import type { Severity } from '../../model/types'
import { Badge, Meter, StatusIcon, statusLook, type Tone } from '../../ui'
import type { Placed } from './layout'
import type { NodeStats } from './stats'

export const severityTone: Record<Severity, Tone> = {
  critical: 'danger',
  high: 'danger',
  medium: 'warn',
  low: 'info',
  info: 'neutral',
}

export type NodeState = 'failed' | 'running' | 'queued' | 'done'

export const stateOf = (s: NodeStats): NodeState => {
  if (s.failed > 0 || s.conclusion === 'failure' || s.conclusion === 'timed_out') return 'failed'
  if (s.status === 'in_progress') return 'running'
  if (s.status !== 'completed') return 'queued'
  return 'done'
}

const RING_R = 8
const RING_C = 2 * Math.PI * RING_R

export const Ring = ({ pct }: { pct: number }) => {
  const v = Math.max(0, Math.min(100, pct))
  return (
    <span className="cv-ring" role="img" aria-label={`${Math.round(v)}% done`}>
      <svg width="22" height="22" viewBox="0 0 22 22" aria-hidden>
        <circle className="cv-ring-track" cx="11" cy="11" r={RING_R} />
        <circle
          className="cv-ring-fill"
          cx="11"
          cy="11"
          r={RING_R}
          strokeDasharray={RING_C}
          strokeDashoffset={RING_C * (1 - v / 100)}
          transform="rotate(-90 11 11)"
        />
      </svg>
      <span className="mono">{Math.round(v)}%</span>
    </span>
  )
}

const barTone = (v: number, running: boolean) =>
  v >= 90 ? 'danger' : v >= 75 ? 'warn' : running ? 'accent' : 'neutral'

const Bar = ({ name, value, running }: { name: string; value: number | null; running: boolean }) => (
  <span className="cv-bar">
    <span className="cv-bar-name">{name}</span>
    {value === null ? (
      <span className="cv-bar-none" aria-hidden />
    ) : (
      <Meter value={value} label={`${name} ${Math.round(value)}%`} tone={barTone(value, running)} />
    )}
    <span className="mono cv-bar-val">{value === null ? '–' : Math.round(value)}</span>
  </span>
)

export type NodeCardProps = {
  item: Placed
  title: string
  stats: NodeStats
  selected: boolean
  focusable: boolean
  onActivate: () => void
  onHover: (id: string | null) => void
}

export const ariaOf = (title: string, s: NodeStats): string => {
  const look = statusLook(s.status, s.conclusion)
  const pct = s.status === 'in_progress' && s.pct !== null ? ` ${Math.round(s.pct)}%` : ''
  return `${title}, ${look.label}${pct}, ${duration(s.duration_s)}`
}

export const NodeCard = ({ item, title, stats, selected, focusable, onActivate, onHover }: NodeCardProps) => {
  const state = stateOf(stats)
  const group = item.kind === 'group'
  const running = state === 'running'
  const cls = ['cv-node', `is-${state}`, group ? 'is-group' : '', selected ? 'is-selected' : '']
    .filter(Boolean)
    .join(' ')
  return (
    <button
      type="button"
      className={cls}
      data-cv-node={item.id}
      style={{ transform: `translate(${item.x}px, ${item.y}px)`, inlineSize: item.w, blockSize: item.h }}
      tabIndex={focusable ? 0 : -1}
      aria-pressed={group ? undefined : selected}
      aria-expanded={group ? false : undefined}
      aria-label={ariaOf(title, stats)}
      onClick={onActivate}
      onPointerEnter={(e) => e.pointerType === 'mouse' && onHover(item.id)}
      onPointerLeave={() => onHover(null)}
      onFocus={() => onHover(item.id)}
      onBlur={() => onHover(null)}
    >
      {group ? (
        <>
          <span className="cv-layer" aria-hidden />
          <span className="cv-layer is-far" aria-hidden />
        </>
      ) : null}
      <span className="cv-top">
        <StatusIcon status={stats.status} conclusion={stats.conclusion} size={16} />
        <span className="cv-title">{title}</span>
        {running && stats.pct !== null ? <Ring pct={stats.pct} /> : null}
      </span>
      <span className="cv-mid mono">
        <span>{duration(stats.duration_s)}</span>
        {stats.queue_s > 0 ? <span className="muted">queued {duration(stats.queue_s)}</span> : null}
        {group ? <span className="muted">{stats.count} jobs</span> : null}
        {stats.findings > 0 && stats.top_severity ? (
          <span className="cv-find">
            <Badge tone={severityTone[stats.top_severity]}>
              {stats.findings} {stats.top_severity}
            </Badge>
          </span>
        ) : null}
      </span>
      <span className="cv-bars">
        <Bar name="cpu" value={stats.cpu_avg} running={running} />
        <Bar name="mem" value={stats.mem_peak_pct} running={running} />
      </span>
    </button>
  )
}
