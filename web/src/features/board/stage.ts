import type { Node } from '../../lib/board'
import { laidOut, type Box, type Kinds, type Laid, type Measures, type Room } from '../../lib/boardLayout'
import { EASE, MOTION, prefersReducedMotion } from '../../lib/motion'

const ONE_COLUMN_REM = 52

export type Scene = { root: Node; whole: string | null }

type Keep = (el: HTMLElement | null) => (() => void) | undefined

/** Puts the panes and the lines of a board where its layout says, straight into their styles and never through React. `would` is where another board has them, and `mark` shows where a pane that is carried would land. */
export type Stage = {
  host: Keep
  landing: Keep
  keep: (id: string) => Keep
  show: (scene: Scene) => void
  draft: (root: Node) => void
  mark: (box: Box | null) => void
  pane: (id: string) => HTMLElement | undefined
  corner: () => Box
  root: () => Node | null
  laid: () => Laid
  would: (root: Node) => Laid
  room: () => Room
}

const NOTHING: Laid = { boxes: new Map(), lines: [] }

const place = (el: HTMLElement, { x, y, w, h }: Box): void => {
  el.style.translate = `${x}px ${y}px`
  el.style.inlineSize = `${w}px`
  el.style.blockSize = `${h}px`
}

const unplace = (el: HTMLElement): void => {
  el.style.translate = ''
  el.style.inlineSize = ''
  el.style.blockSize = ''
}

const move = (el: HTMLElement, frames: Keyframe[]): Animation | null =>
  prefersReducedMotion() ? null : el.animate(frames, { duration: MOTION.settle, easing: EASE.settle })

const glide = (el: HTMLElement, from: Box, to: Box): void => {
  if (from.x !== to.x || from.y !== to.y)
    move(el, [{ translate: `${from.x}px ${from.y}px` }, { translate: `${to.x}px ${to.y}px` }])
}

const reveal = (el: HTMLElement, from: Box, { w, h }: Room): Animation | null =>
  move(el, [
    { clipPath: `inset(${from.y}px ${w - from.x - from.w}px ${h - from.y - from.h}px ${from.x}px)` },
    { clipPath: 'inset(0)' },
  ])

/** `kinds` says in rem what room a pane needs. `onOneColumn` hears whether the board is too narrow for more than one column, where the page lays its panes out itself; `onCovering` hears which pane covers all the others, once nothing of them can be seen. */
export const createStage = (
  kinds: Kinds,
  onOneColumn: (oneColumn: boolean) => void,
  onCovering: (id: string | null) => void,
): Stage => {
  const kept = new Map<string, HTMLElement>()
  let board: HTMLElement | null = null
  let landing: HTMLElement | null = null
  let scene: Scene | null = null
  let laid = NOTHING
  let room: Room = { w: 0, h: 0 }
  let oneColumn = false
  let growing: Animation | null = null
  let measures: Measures = { ...kinds, gap: 1, bar: 40 }

  const whole = (): Box => ({ x: 0, y: 0, ...room })

  const draw = (root: Node): void => {
    if (oneColumn || room.w === 0) {
      laid = NOTHING
      for (const el of kept.values()) unplace(el)
      return
    }
    laid = laidOut(root, room, measures)
    for (const [id, box] of laid.boxes) {
      const el = kept.get(id)
      if (el) place(el, id === scene?.whole ? whole() : box)
    }
    for (const line of laid.lines) {
      const el = kept.get(line.id)
      if (el) place(el, line.box)
    }
  }

  const cover = (id: string | null, before: ReadonlyMap<string, Box>): void => {
    const el = id === null ? undefined : kept.get(id)
    const from = id === null ? undefined : before.get(id)
    growing?.cancel()
    growing = el && from ? reveal(el, from, room) : null
    if (growing) growing.onfinish = () => onCovering(id)
    else onCovering(id)
  }

  const measure = (w: number, h: number): void => {
    if (!board) return
    const rem = Number.parseFloat(getComputedStyle(document.documentElement).fontSize)
    const { rowGap, gridAutoRows } = getComputedStyle(board)
    room = { w: Math.floor(w), h: Math.floor(h) }
    measures = {
      gap: Number.parseFloat(rowGap) || 0,
      bar: Number.parseFloat(gridAutoRows) || 40,
      narrowest: (p) => kinds.narrowest(p) * rem,
      lowest: (p, width) => kinds.lowest(p, width / rem) * rem,
      isFigure: kinds.isFigure,
    }
    const narrow = w < ONE_COLUMN_REM * rem
    if (narrow !== oneColumn) {
      oneColumn = narrow
      onOneColumn(narrow)
    }
    if (scene) draw(scene.root)
  }

  return {
    host: (el) => {
      if (!el) return undefined
      board = el
      measure(el.clientWidth, el.clientHeight)
      const watch = new ResizeObserver(([entry]) => {
        if (entry) measure(entry.contentRect.width, entry.contentRect.height)
      })
      watch.observe(el)
      return () => {
        watch.disconnect()
        board = null
      }
    },
    landing: (el) => {
      landing = el
      return () => {
        landing = null
      }
    },
    keep: (id) => (el) => {
      if (!el) return undefined
      kept.set(id, el)
      return () => {
        if (kept.get(id) === el) kept.delete(id)
      }
    },
    show: (next) => {
      const before = laid.boxes
      const was = scene
      scene = next
      draw(next.root)
      if (!was || laid.boxes.size === 0) {
        if (next.whole !== null) onCovering(next.whole)
        return
      }
      if (next.whole !== was.whole) {
        cover(next.whole, before)
        return
      }
      for (const [id, to] of laid.boxes) {
        const el = kept.get(id)
        const from = before.get(id)
        if (el && from) glide(el, from, to)
      }
    },
    draft: draw,
    mark: (box) => {
      if (!landing) return
      landing.toggleAttribute('data-shown', box !== null)
      if (box) place(landing, box)
    },
    pane: (id) => kept.get(id),
    corner: () => {
      const { left, top } = board?.getBoundingClientRect() ?? { left: 0, top: 0 }
      return { x: left, y: top, ...room }
    },
    root: () => scene?.root ?? null,
    laid: () => laid,
    would: (next) => laidOut(next, room, measures),
    room: () => room,
  }
}
