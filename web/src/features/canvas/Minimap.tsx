import type { PointerEvent } from 'react'
import type { Layout } from './layout'
import type { NodeState } from './Block'
import { visibleRect, type Size, type Transform } from './viewport'

const W = 168
const H = 104

export type MinimapProps = {
  layout: Layout
  states: ReadonlyMap<string, NodeState>
  t: Transform
  size: Size
  onCenter: (wx: number, wy: number) => void
}

export const Minimap = ({ layout, states, t, size, onCenter }: MinimapProps) => {
  const s = Math.min(W / layout.width, H / layout.height)
  const ox = (W - layout.width * s) / 2
  const oy = (H - layout.height * s) / 2
  const v = visibleRect(t, size)

  const point = (e: PointerEvent<SVGSVGElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    onCenter(((e.clientX - r.left) * (W / r.width) - ox) / s, ((e.clientY - r.top) * (H / r.height) - oy) / s)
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
        point(e)
      }}
      onPointerMove={(e) => e.buttons === 1 && point(e)}
    >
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
          className={`cv-mm-node is-${states.get(i.id) ?? 'queued'}`}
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
      <rect
        className="cv-mm-view"
        x={ox + v.x * s}
        y={oy + v.y * s}
        width={v.w * s}
        height={v.h * s}
        rx={2}
      />
    </svg>
  )
}
