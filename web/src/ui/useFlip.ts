import { useLayoutEffect, useRef, type RefObject } from 'react'
import { EASE, MOTION, prefersReducedMotion } from '../lib/motion'

type Spot = {
  top: number
  left: number
  width: number
  height: number
  cells: number[]
  parent: Element | null
}

type Layout = { rows: HTMLElement[]; spots: Map<HTMLElement, Spot>; width: number }

const rowsOf = (list: HTMLElement): HTMLElement[] =>
  Array.from(list.children).filter((n): n is HTMLElement => n instanceof HTMLElement && !n.dataset.ghost)

const cellsOf = (row: HTMLElement): number[] =>
  row instanceof HTMLTableRowElement && getComputedStyle(row).display === 'table-row'
    ? Array.from(row.cells, (c) => c.offsetWidth)
    : []

const layoutOf = (list: HTMLElement): Layout => {
  const rows = rowsOf(list)
  const cells = rows[0] ? cellsOf(rows[0]) : []
  return {
    rows,
    width: list.offsetWidth,
    spots: new Map(
      rows.map((r) => [
        r,
        {
          top: r.offsetTop,
          left: r.offsetLeft,
          width: r.offsetWidth,
          height: r.offsetHeight,
          cells,
          parent: r.offsetParent,
        },
      ]),
    ),
  }
}

const sameRows = (a: readonly HTMLElement[], b: readonly HTMLElement[]): boolean =>
  a.length === b.length && a.every((r, i) => r === b[i])

const midway = (row: HTMLElement): number => {
  const { transform } = getComputedStyle(row)
  return transform === 'none' ? 0 : new DOMMatrixReadOnly(transform).m42
}

type Window = { top: number; bottom: number }

const windowOf = (list: HTMLElement, first: HTMLElement | undefined): Window => {
  const shift = list.getBoundingClientRect().top - (first?.offsetTop ?? 0)
  return { top: -shift, bottom: innerHeight - shift }
}

const seen = (top: number, height: number, w: Window): boolean => top + height > w.top && top < w.bottom

const tableGhost = (row: HTMLTableRowElement, spot: Spot, list: HTMLElement): HTMLElement => {
  const table = document.createElement('table')
  const body = document.createElement('tbody')
  table.className = list.closest('table')?.className ?? ''
  table.style.tableLayout = 'fixed'
  Array.from(row.cells).forEach((c, i) => {
    c.style.inlineSize = `${spot.cells[i] ?? 0}px`
  })
  body.append(row)
  table.append(body)
  return table
}

const fadeAway = (row: HTMLElement, spot: Spot, list: HTMLElement): void => {
  const host = list.closest('table')?.parentElement ?? list
  const ghost =
    row instanceof HTMLTableRowElement && spot.cells.length > 0 ? tableGhost(row, spot, list) : row
  ghost.dataset.ghost = ''
  ghost.setAttribute('aria-hidden', 'true')
  ghost.inert = true
  Object.assign(ghost.style, {
    position: 'absolute',
    insetBlockStart: `${spot.top}px`,
    insetInlineStart: `${spot.left}px`,
    inlineSize: `${spot.width}px`,
    blockSize: `${spot.height}px`,
    margin: '0',
    pointerEvents: 'none',
  })
  host.append(ghost)
  if (ghost.offsetParent !== spot.parent) {
    ghost.remove()
    return
  }
  const gone = ghost.animate([{ opacity: 1 }, { opacity: 0 }], {
    duration: MOTION.out,
    easing: EASE.settle,
    fill: 'forwards',
  })
  gone.addEventListener('finish', () => ghost.remove())
  gone.addEventListener('cancel', () => ghost.remove())
}

/** How many rows may leave on their own; past it the list is another list, and only the new one fades in. */
const LEAVERS = 12

const play = (list: HTMLElement, was: Layout, now: Layout): void => {
  const w = windowOf(list, now.rows[0])
  const reach = w.bottom - w.top
  const glide = { duration: MOTION.settle, easing: EASE.settle }
  const moves: (() => void)[] = []
  for (const row of now.rows) {
    const to = now.spots.get(row)!
    const from = was.spots.get(row)
    if (!from) {
      if (seen(to.top, to.height, w))
        moves.push(() => void row.animate([{ opacity: 0 }, { opacity: 1 }], glide))
      continue
    }
    const by = from.top + midway(row) - to.top
    if (Math.abs(by) < 1) continue
    if (!seen(to.top, to.height, w) && !seen(from.top, from.height, w)) continue
    const dy = Math.sign(by) * Math.min(Math.abs(by), reach)
    moves.push(() => void row.animate([{ transform: `translateY(${dy}px)` }, { transform: 'none' }], glide))
  }
  for (const move of moves) move()
  const left = was.rows.filter((r) => !now.spots.has(r))
  if (left.length > LEAVERS || now.rows.length === 0) return
  for (const row of left) {
    const spot = was.spots.get(row)!
    if (!row.isConnected && seen(spot.top, spot.height, w)) fadeAway(row, spot, list)
  }
}

const useRows = (list: RefObject<HTMLElement | null>, on: unknown): void => {
  const was = useRef<Layout | null>(null)
  useLayoutEffect(
    function glideRows() {
      const el = list.current
      if (!el) return
      const before = was.current
      if (before && sameRows(before.rows, rowsOf(el))) return
      const now = layoutOf(el)
      was.current = now
      if (before && before.rows.length > 0 && before.width === now.width && !prefersReducedMotion())
        play(el, before, now)
    },
    [list, on],
  )
  useLayoutEffect(
    function remeasure() {
      const el = list.current
      if (!el || typeof ResizeObserver === 'undefined') return undefined
      const watch = new ResizeObserver(() => {
        was.current = layoutOf(el)
      })
      watch.observe(el)
      return () => watch.disconnect()
    },
    [list],
  )
}

/** Glides the children of a list to their new place when `keys` change: a row that stays moves there, a new one fades in and one that left fades out.
 * Rows are told apart by their element, so give each a React key. */
export const useFlip = (list: RefObject<HTMLElement | null>, keys: readonly string[]): void =>
  useRows(list, keys.join('\n'))
