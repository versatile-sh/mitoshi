import { memo } from 'react'
import { bytes, duration } from '../../lib/format'
import type { Saturation, Severity } from '../../model/types'
import { Badge, Icon, Meter, StatusIcon, statusLook, type Tone } from '../../ui'
import { Glyph } from './glyphs'
import type { NodeStats } from './stats'
import type { Rect } from './types'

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

const Gauge = ({
  name,
  value,
  running,
  hint,
}: {
  name: string
  value: number
  running: boolean
  hint: string
}) => (
  <span className="cv-bar" title={hint}>
    <span className="cv-bar-name">{name}</span>
    <Meter value={value} label={`${hint} ${Math.round(value)}%`} tone={barTone(value, running)} />
    <span className="mono cv-bar-val">{Math.round(value)}</span>
  </span>
)

export const satLabel: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'cpu sat',
  memory: 'mem sat',
  io: 'io sat',
}

const satShort: Record<Exclude<Saturation, ''>, string> = { cpu: 'cpu', memory: 'mem', io: 'io' }

const severityShort: Record<Severity, string> = {
  critical: 'crit',
  high: 'high',
  medium: 'med',
  low: 'low',
  info: 'info',
}

export const satHint: Record<Exclude<Saturation, ''>, string> = {
  cpu: 'CPU saturated: the run queue was longer than the cores',
  memory: 'Memory saturated: the runner was reclaiming or swapping',
  io: 'I/O saturated: processes waited on the disk',
}

const started = (s: NodeStats): boolean => s.status === 'in_progress' || s.status === 'completed'

const parentLabel = (parent: string): string => (parent === 'workflow' ? 'run' : parent)

export const ariaOf = (title: string, s: NodeStats, parent = '', critical = false): string => {
  const look = statusLook(s.status, s.conclusion)
  const pct = s.status === 'in_progress' && s.pct !== null ? ` ${Math.round(s.pct)}%` : ''
  const parts = [`${title}, ${look.label}${pct}, ${duration(s.duration_s)}`]
  if (s.share !== null && parent) parts.push(`${Math.round(s.share)}% of the ${parentLabel(parent)}`)
  if (s.queue_s > 0 && parent === 'workflow') parts.push(`queued ${duration(s.queue_s)}`)
  if (critical) parts.push('on the critical path')
  if (s.cpu_avg !== null) parts.push(`cpu ${Math.round(s.cpu_avg)}%`)
  if (s.mem_pct !== null)
    parts.push(`memory ${s.mem_kind === 'avg' ? 'average' : 'peak'} ${Math.round(s.mem_pct)}%`)
  if (s.saturation) parts.push(`${s.saturation} saturated`)
  if (s.findings > 0 && s.top_severity) parts.push(`${s.findings} findings, top ${s.top_severity}`)
  return parts.join(', ')
}

export type BlockKind = 'job' | 'group' | 'step'

export type BlockProps = {
  kind: BlockKind
  id: string
  rect: Rect
  title: string
  stats: NodeStats
  selected: boolean
  open: boolean
  expandable: boolean
  focusable: boolean
  critical: boolean
  parent: string
  onActivate: (id: string) => void
  onFindings: (id: string) => void
  onHover: (id: string | null) => void
}

const sameRect = (a: Rect, b: Rect): boolean => a.x === b.x && a.y === b.y && a.w === b.w && a.h === b.h

const sameStats = (a: NodeStats, b: NodeStats): boolean => {
  const x = Object.values(a)
  const y = Object.values(b)
  return x.length === y.length && x.every((v, i) => Object.is(v, y[i]))
}

const sameBlock = (a: BlockProps, b: BlockProps): boolean =>
  a.id === b.id &&
  a.kind === b.kind &&
  a.title === b.title &&
  a.selected === b.selected &&
  a.open === b.open &&
  a.expandable === b.expandable &&
  a.focusable === b.focusable &&
  a.critical === b.critical &&
  a.parent === b.parent &&
  a.onActivate === b.onActivate &&
  a.onFindings === b.onFindings &&
  a.onHover === b.onHover &&
  sameRect(a.rect, b.rect) &&
  sameStats(a.stats, b.stats)

export const place = (r: Rect) => ({
  transform: `translate(${r.x}px, ${r.y}px)`,
  inlineSize: r.w,
  blockSize: r.h,
})

const BlockView = ({
  kind,
  id,
  rect,
  title,
  stats,
  selected,
  open,
  expandable,
  focusable,
  critical,
  parent,
  onActivate,
  onFindings,
  onHover,
}: BlockProps) => {
  const state = stateOf(stats)
  const group = kind === 'group'
  const running = state === 'running'
  const cls = [
    'cv-node',
    `is-${state}`,
    `is-${kind}`,
    selected ? 'is-selected' : '',
    open ? 'is-open' : '',
    critical ? 'is-critical' : '',
  ]
    .filter(Boolean)
    .join(' ')
  const sat = stats.saturation === '' ? null : stats.saturation
  const disk = stats.disk_read + stats.disk_write > 0
  const expandState = group ? false : expandable ? open : undefined
  return (
    <div
      className={cls}
      data-cv-node={id}
      style={place(rect)}
      onPointerEnter={(e) => e.pointerType === 'mouse' && onHover(id)}
      onPointerLeave={() => onHover(null)}
      onFocus={() => onHover(id)}
      onBlur={() => onHover(null)}
    >
      <button
        type="button"
        className="cv-hit"
        tabIndex={focusable ? 0 : -1}
        aria-pressed={group || expandable ? undefined : selected}
        aria-expanded={expandState}
        aria-current={selected ? 'true' : undefined}
        aria-label={ariaOf(title, stats, parent, critical)}
        onClick={() => onActivate(id)}
      />
      {group ? (
        <>
          <span className="cv-layer" aria-hidden />
          <span className="cv-layer is-far" aria-hidden />
        </>
      ) : null}
      <span className="cv-top">
        <StatusIcon status={stats.status} conclusion={stats.conclusion} size={16} />
        <span className="cv-title">{title}</span>
        {critical ? (
          <span className="crit" title="On the critical path: these jobs set when the run ends" />
        ) : null}
        {running && stats.pct !== null ? <Ring pct={stats.pct} /> : null}
        {expandable ? (
          <span className="cv-chev" aria-hidden>
            <Glyph name="chevron" size={14} />
          </span>
        ) : null}
      </span>
      <span className="cv-mid mono">
        <span className="cv-dur">{duration(stats.duration_s)}</span>
        {stats.share !== null ? (
          <>
            <span className="cv-share" aria-hidden>
              <span style={{ inlineSize: `${Math.max(2, stats.share)}%` }} />
            </span>
            <span
              className="cv-pct"
              title={`${Math.round(stats.share)}% of the ${parentLabel(parent)}`}
              aria-hidden
            >
              {Math.round(stats.share)}%
            </span>
          </>
        ) : (
          <span className="cv-share-gap" />
        )}
        {group ? <span className="cv-jobs muted">{stats.count} jobs</span> : null}
        {sat ? (
          <Badge tone="warn" title={satHint[sat]}>
            <Icon name="alert" size={10} />
            {satShort[sat]}
          </Badge>
        ) : null}
        {stats.findings > 0 && stats.top_severity ? (
          <button
            type="button"
            className="cv-find-btn"
            aria-label={`${stats.findings} findings, top ${stats.top_severity}. Open them in the panel`}
            onClick={() => onFindings(id)}
          >
            <Badge tone={severityTone[stats.top_severity]} title={`${stats.findings} ${stats.top_severity}`}>
              {stats.findings} {severityShort[stats.top_severity]}
            </Badge>
          </button>
        ) : null}
      </span>
      {stats.sampled ? (
        <span className="cv-bars">
          {stats.cpu_avg !== null ? (
            <Gauge name="cpu" value={stats.cpu_avg} running={running} hint="CPU average" />
          ) : null}
          {stats.mem_pct !== null ? (
            <Gauge
              name="mem"
              value={stats.mem_pct}
              running={running}
              hint={stats.mem_kind === 'avg' ? 'Memory average' : 'Memory peak'}
            />
          ) : null}
        </span>
      ) : (
        <span className="cv-bars is-none">
          <Glyph name="no-samples" size={14} />
          {started(stats) ? 'no samples' : 'not started'}
        </span>
      )}
      <span className="cv-meta mono">
        {stats.queue_s > 0 && kind !== 'step' ? (
          <span className="cv-queue" title={`Queued ${duration(stats.queue_s)} before a runner picked it up`}>
            queued {duration(stats.queue_s)}
          </span>
        ) : null}
        {disk ? (
          <span
            className="cv-disk"
            title={`Disk read ${bytes(stats.disk_read)}, written ${bytes(stats.disk_write)}`}
          >
            <Icon name="disk" size={10} />
            {bytes(stats.disk_read)} / {bytes(stats.disk_write)}
          </span>
        ) : null}
      </span>
    </div>
  )
}

export const Block = memo(BlockView, sameBlock)

export type FoldBlockProps = {
  id: string
  rect: Rect
  count: number
  total: number
  focusable: boolean
  selected: boolean
  onOpen: (id: string) => void
  onHover: (id: string | null) => void
}

const sameFold = (a: FoldBlockProps, b: FoldBlockProps): boolean =>
  a.id === b.id &&
  a.count === b.count &&
  a.total === b.total &&
  a.focusable === b.focusable &&
  a.selected === b.selected &&
  a.onOpen === b.onOpen &&
  a.onHover === b.onHover &&
  sameRect(a.rect, b.rect)

const FoldView = ({ id, rect, count, total, focusable, selected, onOpen, onHover }: FoldBlockProps) => (
  <div
    className={`cv-node is-fold${selected ? ' is-selected' : ''}`}
    data-cv-node={id}
    style={place(rect)}
    onPointerEnter={(e) => e.pointerType === 'mouse' && onHover(id)}
    onPointerLeave={() => onHover(null)}
    onFocus={() => onHover(id)}
    onBlur={() => onHover(null)}
  >
    <button
      type="button"
      className="cv-hit"
      tabIndex={focusable ? 0 : -1}
      aria-expanded={false}
      aria-label={`Show ${count} quick steps, ${duration(total)} together`}
      onClick={() => onOpen(id)}
    />
    <span className="cv-fold-title">{count} quick steps</span>
    <span className="cv-fold-meta mono">{duration(total)} together</span>
  </div>
)

export const FoldBlock = memo(FoldView, sameFold)
