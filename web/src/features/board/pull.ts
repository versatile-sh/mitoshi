import type { PointerEvent as Press } from 'react'
import type { Node } from '../../lib/board'
import { pulled, restOf, type Line } from '../../lib/boardLayout'
import { holdSizes, letSizesGo, settleSizes } from '../../lib/hold'
import type { Stage } from './stage'

const SNAP = 8
const REST_MS = 120

type Pull = { stage: Stage; root: Node; line: Line; onDone: (root: Node) => void }

/** Moves a line of the board with the pointer. The panes follow without React, the charts draw themselves anew when the pointer rests, and the board hears of it once, at the end; Escape puts the line back. */
export const pullLine = (press: Press<HTMLElement>, { stage, root, line, onDone }: Pull): void => {
  const el = press.currentTarget
  const { lines } = stage.laid()
  const along = (e: { clientX: number; clientY: number }): number =>
    line.dir === 'row' ? e.clientX : e.clientY
  const start = along(press)
  const listening = new AbortController()
  const { signal } = listening
  let at = line.at
  let frame = 0
  let rest = 0

  const follow = (): void => {
    frame = 0
    stage.draft(pulled(root, line, at))
  }
  const onMove = (e: PointerEvent): void => {
    const to = line.at + along(e) - start
    at = restOf(line, lines, to, e.altKey ? 0 : SNAP)
    el.toggleAttribute('data-snapped', at !== to && !e.altKey)
    frame ||= requestAnimationFrame(follow)
    clearTimeout(rest)
    rest = window.setTimeout(settleSizes, REST_MS)
  }
  const end = (keep: boolean): void => {
    listening.abort()
    cancelAnimationFrame(frame)
    clearTimeout(rest)
    el.removeAttribute('data-pulled')
    el.removeAttribute('data-snapped')
    if (keep && at !== line.at) onDone(pulled(root, line, at))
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
  el.setAttribute('data-pulled', '')
  el.addEventListener('pointermove', onMove, { signal })
  el.addEventListener('pointerup', () => end(true), { signal })
  el.addEventListener('pointercancel', () => end(false), { signal })
  window.addEventListener('keydown', onKey, { signal, capture: true })
}
