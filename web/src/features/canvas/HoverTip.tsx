import { useSyncExternalStore } from 'react'
import { bytes, duration, pct } from '../../lib/format'
import { statusLook } from '../../ui'
import { satLabel, type BlockKind } from './Block'
import type { Box } from './layout'
import type { NodeStats } from './stats'
import { useMoving } from './useViewport'
import type { ViewportStore } from './viewportStore'

export type Info = { kind: BlockKind; title: string; full: string; stats: NodeStats }

export type HoverStore = {
  get: () => string | null
  set: (id: string | null) => void
  subscribe: (cb: () => void) => () => void
}

export const createHover = (): HoverStore => {
  let current: string | null = null
  const listeners = new Set<() => void>()
  return {
    get: () => current,
    set: (id) => {
      if (id === current) return
      current = id
      for (const l of listeners) l()
    },
    subscribe: (cb) => {
      listeners.add(cb)
      return () => {
        listeners.delete(cb)
      }
    },
  }
}

export type HoverTipProps = {
  hover: HoverStore
  store: ViewportStore
  infos: ReadonlyMap<string, Info>
  boxes: ReadonlyMap<string, Box>
}

export const HoverTip = ({ hover, store, infos, boxes }: HoverTipProps) => {
  const id = useSyncExternalStore(hover.subscribe, hover.get)
  const moving = useMoving(store)
  const info = id ? infos.get(id) : undefined
  const box = id ? boxes.get(id) : undefined
  if (!info || !box || moving) return null
  const t = store.current()
  const { stats } = info
  const look = statusLook(stats.status, stats.conclusion)
  const scope = info.kind === 'step' ? 'job' : 'run'
  return (
    <div
      className="cv-tip"
      role="presentation"
      style={{
        insetInlineStart: t.x + (box.x + box.w / 2) * t.k,
        insetBlockStart: t.y + box.y * t.k,
      }}
    >
      <strong>{info.full}</strong>
      <span>
        {look.label}
        {stats.status === 'in_progress' && stats.pct !== null ? ` · ${Math.round(stats.pct)}%` : ''}
      </span>
      <span className="mono">
        wall {duration(stats.duration_s)}
        {info.kind === 'step' ? '' : ` · queued ${duration(stats.queue_s)}`}
        {stats.share !== null ? ` · ${Math.round(stats.share)}% of the ${scope}` : ''}
      </span>
      {stats.sampled ? (
        <span className="mono">
          cpu {pct(stats.cpu_avg)} · mem {stats.mem_kind} {pct(stats.mem_pct)}
        </span>
      ) : (
        <span className="mono">no runner samples</span>
      )}
      {stats.disk_read + stats.disk_write > 0 ? (
        <span className="mono">
          disk read {bytes(stats.disk_read)} · written {bytes(stats.disk_write)}
        </span>
      ) : null}
      {stats.saturation ? <span className="mono">saturation: {satLabel[stats.saturation]}</span> : null}
      {info.kind === 'group' ? (
        <span className="mono">
          {stats.count} jobs · {stats.failed} failed · {stats.running} running
        </span>
      ) : null}
      {stats.findings > 0 ? (
        <span>
          {stats.findings} findings, top {stats.top_severity}
        </span>
      ) : null}
    </div>
  )
}
