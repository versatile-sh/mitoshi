import type { PointerEvent as Press } from 'react'
import type { Node } from '../../lib/board'
import { linesAt, pulled, restOf, type Line } from '../../lib/boardLayout'
import { holdSizes, letSizesGo, settleSizes } from '../../lib/hold'
import type { Stage } from './stage'

const SNAP = 8
const REST_MS = 120
const REACH = { fine: 4, coarse: 12 }

type Pull = { stage: Stage; root: Node; onDone: (root: Node) => void }

/** The lines that a pointer on the line `id` takes: that one, and where lines meet all of them. */
export const linesUnder = (
  stage: Stage,
  id: string,
  at: { clientX: number; clientY: number; pointerType?: string },
): Line[] => {
  const { lines } = stage.laid()
  const own = lines.filter((l) => l.id === id)
  const corner = stage.corner()
  const reach = (at.pointerType ?? 'mouse') === 'mouse' ? REACH.fine : REACH.coarse
  const met = linesAt(lines, { x: at.clientX - corner.x, y: at.clientY - corner.y }, reach)
  return [...own, ...met.filter((l) => l.id !== id)]
}

/** Moves the lines under the pointer with it, two directions at once where lines meet. The panes follow without React, the charts draw themselves anew when the pointer rests, and the board hears of it once, at the end; Escape puts the lines back. */
export const pullLines = (press: Press<HTMLElement>, id: string, { stage, root, onDone }: Pull): void => {
  const el = press.currentTarget
  const { lines } = stage.laid()
  const held = linesUnder(stage, id, press)
  if (held.length === 0) return
  const marks = held.flatMap((l) => stage.pane(l.id) ?? [])
  const from = { x: press.clientX, y: press.clientY }
  const listening = new AbortController()
  const { signal } = listening
  const places = new Map(held.map((l) => [l, l.at]))
  let frame = 0
  let rest = 0

  const drawn = (): Node =>
    held.reduce((board, line) => pulled(board, line, places.get(line) ?? line.at), root)
  const isMoved = (): boolean => held.some((l) => places.get(l) !== l.at)
  const follow = (): void => {
    frame = 0
    stage.draft(drawn())
  }
  const onMove = (e: PointerEvent): void => {
    for (const line of held) {
      const by = line.dir === 'row' ? e.clientX - from.x : e.clientY - from.y
      const to = line.at + by
      const isStill = held.length > 1 && Math.abs(by) < SNAP
      const at = isStill ? line.at : restOf(line, lines, to, e.altKey ? 0 : SNAP)
      places.set(line, at)
      stage.pane(line.id)?.toggleAttribute('data-snapped', at !== to && !isStill && !e.altKey)
    }
    frame ||= requestAnimationFrame(follow)
    clearTimeout(rest)
    rest = window.setTimeout(settleSizes, REST_MS)
  }
  const end = (keep: boolean): void => {
    listening.abort()
    cancelAnimationFrame(frame)
    clearTimeout(rest)
    for (const m of marks) {
      m.removeAttribute('data-pulled')
      m.removeAttribute('data-snapped')
    }
    if (keep && isMoved()) onDone(drawn())
    else stage.draft(root)
    letSizesGo()
  }
  const onKey = (e: KeyboardEvent): void => {
    if (e.key !== 'Escape') return
    e.preventDefault()
    e.stopPropagation()
    end(false)
  }

  press.preventDefault()
  holdSizes()
  el.setPointerCapture(press.pointerId)
  for (const m of marks) m.setAttribute('data-pulled', '')
  el.addEventListener('pointermove', onMove, { signal })
  el.addEventListener('pointerup', () => end(true), { signal })
  el.addEventListener('pointercancel', () => end(false), { signal })
  window.addEventListener('keydown', onKey, { signal, capture: true })
}
