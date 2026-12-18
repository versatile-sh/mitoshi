import { memo, type PointerEvent } from 'react'
import type { NodeState } from './Block'
import type { Layout } from './layout'
import { useViewState } from './useViewport'
import { visibleRect } from './viewport'
import type { ViewportStore } from './viewportStore'

const W = 168
const H = 104

export type MinimapProps = {
  layout: Layout
  states: ReadonlyMap<string, NodeState>
  critical: ReadonlySet<string>
  store: ViewportStore
  onCenter: (wx: number, wy: number, glide: boolean) => void
}

type Scale = { s: number; ox: number; oy: number }

const scaleOf = (layout: Layout): Scale => {
  const s = Math.min(W / layout.width, H / layout.height)
  return { s, ox: (W - layout.width * s) / 2, oy: (H - layout.height * s) / 2 }
}

type ShapesProps = Pick<MinimapProps, 'layout' | 'states' | 'critical'>

const ShapesView = ({ layout, states, critical }: ShapesProps) => {
  const { s, ox, oy } = scaleOf(layout)
  return (
    <>
      {layout.regions.map((r) => (
        <rect
          key={r.id}
          className="cv-mm-region"
          x={ox + r.x * s}
          y={oy + r.y * s}
          width={r.w * s}
          height={r.h * s}
          rx={2}
        />
      ))}
      {[...layout.items, ...layout.steps].map((i) => (
        <rect
          key={i.id}
          className={`cv-mm-node is-${states.get(i.id) ?? 'queued'}${critical.has(i.id) ? ' is-critical' : ''}`}
          x={ox + i.x * s}
          y={oy + i.y * s}
          width={i.w * s}
          height={i.h * s}
          rx={2}
        />
      ))}
      {layout.profiles.map((p) => (
        <rect
          key={`profile:${p.id}`}
          className="cv-mm-profile"
          x={ox + p.x * s}
          y={oy + p.y * s}
          width={p.w * s}
          height={p.h * s}
          rx={2}
        />
      ))}
    </>
  )
}

const Shapes = memo(ShapesView)

const View = ({ layout, store }: { layout: Layout; store: ViewportStore }) => {
  const { t } = useViewState(store)
  const { s, ox, oy } = scaleOf(layout)
  const v = visibleRect(t, store.size())
  return (
    <rect className="cv-mm-view" x={ox + v.x * s} y={oy + v.y * s} width={v.w * s} height={v.h * s} rx={2} />
  )
}

export const Minimap = ({ layout, states, critical, store, onCenter }: MinimapProps) => {
  const { s, ox, oy } = scaleOf(layout)

  const point = (e: PointerEvent<SVGSVGElement>, glide: boolean) => {
    const r = e.currentTarget.getBoundingClientRect()
    onCenter(
      ((e.clientX - r.left) * (W / r.width) - ox) / s,
      ((e.clientY - r.top) * (H / r.height) - oy) / s,
      glide,
    )
  }

  return (
    <svg
      className="cv-minimap"
      data-cv-ui
      width={W}
      height={H}
      viewBox={`0 0 ${W} ${H}`}
      role="img"
      aria-label="Graph overview"
      onPointerDown={(e) => {
        e.currentTarget.setPointerCapture(e.pointerId)
        point(e, true)
      }}
      onPointerMove={(e) => e.buttons === 1 && point(e, false)}
    >
      <Shapes layout={layout} states={states} critical={critical} />
      <View layout={layout} store={store} />
    </svg>
  )
}
