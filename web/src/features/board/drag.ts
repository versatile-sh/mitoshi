import type { PointerEvent as Press } from 'react'
import { isWithin, moved, type Drop, type Node } from '../../lib/board'
import { dropAt, heldIn, markOf, type Point } from '../../lib/boardLayout'
import { EASE, MOTION, prefersReducedMotion } from '../../lib/motion'
import type { Stage } from './stage'

const START = 4
const RIM = 18
const SMALL = { w: 260, h: 160 }

type Drag = { stage: Stage; id: string; onDrop: (root: Node, drop: Drop) => void }

const isSame = (a: Drop | null, b: Drop | null): boolean => a?.on === b?.on && a?.side === b?.side

const easeOut = (t: number): number => 1 - (1 - t) ** 3

/** Carries a pane with the pointer: it follows as a small picture of itself that never leaves the board, a mark shows where it would land, and the board hears of it once, when it is let go. Escape, or letting go outside, puts it back. */
export const dragPane = (press: Press<HTMLElement>, { stage, id, onDrop }: Drag): void => {
  const handle = press.currentTarget
  const pane = stage.pane(id)
  const root = stage.root()
  const laid = stage.laid()
  const box = laid.boxes.get(id)
  if (!pane || !root || !box) return
  const room = stage.room()
  const corner = stage.corner()
  const from = { x: press.clientX, y: press.clientY }
  const grip = { x: from.x - corner.x - box.x, y: from.y - corner.y - box.y }
  const small = Math.min(1, SMALL.w / box.w, SMALL.h / box.h)
  const lifting = prefersReducedMotion() ? 0 : MOTION.fast
  const listening = new AbortController()
  const { signal } = listening
  let liftedAt = 0
  let drop: Drop | null = null
  let next: Node | null = null
  let at: Point = from
  let frame = 0

  const look = (): Drop | null => {
    const point = { x: at.x - corner.x, y: at.y - corner.y }
    return point.x < 0 || point.y < 0 || point.x > room.w || point.y > room.h
      ? null
      : dropAt(laid, room, point, RIM)
  }
  const aim = (): void => {
    const seen = look()
    if (isSame(seen, drop)) return
    drop = seen
    const made = seen && moved(root, id, seen)
    next = made && made !== root && isWithin(made) ? made : null
    stage.mark(next && seen ? markOf(laid, room, seen, stage.would(next).boxes.get(id)?.h) : null)
  }
  const follow = (now: number): void => {
    frame = 0
    const done = lifting === 0 ? 1 : Math.min(1, Math.max(0, now - liftedAt) / lifting)
    const scale = 1 + (small - 1) * easeOut(done)
    const x = heldIn(at.x - corner.x - grip.x * scale, box.w * scale, room.w)
    const y = heldIn(at.y - corner.y - grip.y * scale, box.h * scale, room.h)
    pane.style.transform = `translate(${x - box.x}px, ${y - box.y}px) scale(${scale})`
    if (done < 1) frame = requestAnimationFrame(follow)
    aim()
  }
  const lift = (): void => {
    liftedAt = performance.now()
    pane.dataset['lifted'] = ''
  }
  const onMove = (e: PointerEvent): void => {
    at = { x: e.clientX, y: e.clientY }
    if (liftedAt === 0) {
      if (Math.hypot(at.x - from.x, at.y - from.y) < START) return
      lift()
    }
    frame ||= requestAnimationFrame(follow)
  }
  const land = (): void => {
    const { transform } = pane.style
    pane.style.transform = ''
    delete pane.dataset['lifted']
    if (lifting === 0) return
    pane.dataset['landing'] = ''
    const landing = pane.animate([{ transform }, { transform: 'none' }], {
      duration: MOTION.settle,
      easing: EASE.settle,
    })
    landing.onfinish = () => delete pane.dataset['landing']
  }
  const end = (keep: boolean): void => {
    listening.abort()
    cancelAnimationFrame(frame)
    if (liftedAt === 0) return
    if (keep) aim()
    stage.mark(null)
    land()
    if (keep && next && drop) onDrop(next, drop)
  }

  handle.setPointerCapture(press.pointerId)
  handle.addEventListener('pointermove', onMove, { signal })
  handle.addEventListener('pointerup', () => end(true), { signal })
  handle.addEventListener('pointercancel', () => end(false), { signal })
  window.addEventListener(
    'keydown',
    (e) => {
      if (e.key !== 'Escape' || liftedAt === 0) return
      e.preventDefault()
      e.stopPropagation()
      end(false)
    },
    { signal, capture: true },
  )
}
