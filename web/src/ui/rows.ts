import { useLayoutEffect, useRef } from 'react'
import { prefersReducedMotion } from '../lib/motion'
import { fadeIn } from './fade'
import { cutTo, haunt, isGhost, paneOf, vanish } from './ghost'
import { glide, midway } from './glide'

type Spot = { top: number; left: number; width: number; height: number; cells: number[] }

type Layout = { rows: HTMLElement[]; spots: Map<HTMLElement, Spot>; width: number }

const kids = (el: Element): HTMLElement[] =>
  Array.from(el.children).filter((n): n is HTMLElement => n instanceof HTMLElement && !isGhost(n))

const rowsOf = (list: HTMLElement): HTMLElement[] =>
  list instanceof HTMLTableElement ? Array.from(list.tBodies).flatMap(kids) : kids(list)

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
      rows.map((r) => {
        const inside = r.offsetParent === list
        return [
          r,
          {
            top: r.offsetTop - (inside ? 0 : list.offsetTop),
            left: r.offsetLeft - (inside ? 0 : list.offsetLeft),
            width: r.offsetWidth,
            height: r.offsetHeight,
            cells,
          },
        ]
      }),
    ),
  }
}

const sameRows = (a: readonly HTMLElement[], b: readonly HTMLElement[]): boolean =>
  a.length === b.length && a.every((r, i) => r === b[i])

type Window = { top: number; bottom: number }

const windowOf = (list: HTMLElement): Window => {
  const { top } = list.getBoundingClientRect()
  return { top: -top, bottom: innerHeight - top }
}

const seen = (top: number, height: number, w: Window): boolean => top + height > w.top && top < w.bottom

const tableGhost = (row: HTMLTableRowElement, spot: Spot, table: Element): HTMLElement => {
  const shell = document.createElement('table')
  const body = document.createElement('tbody')
  shell.className = table.className
  if (spot.cells.length > 0) shell.style.tableLayout = 'fixed'
  spot.cells.forEach((width, i) => row.cells[i]?.style.setProperty('inline-size', `${width}px`))
  body.append(row)
  shell.append(body)
  return shell
}

const fadeAway = (row: HTMLElement, spot: Spot, list: HTMLElement): void => {
  const table = list.closest('table')
  const at = list.getBoundingClientRect()
  const top = at.top + spot.top
  const left = at.left + spot.left
  const cut = cutTo({ top, left, right: left + spot.width, bottom: top + spot.height }, paneOf(list))
  const ghost = table && row instanceof HTMLTableRowElement ? tableGhost(row, spot, table) : row
  if (cut === null || !haunt(ghost)) return
  Object.assign(ghost.style, {
    position: 'absolute',
    insetBlock: '0 auto',
    insetInline: '0 auto',
    inlineSize: `${spot.width}px`,
    blockSize: `${spot.height}px`,
    margin: '0',
    clipPath: cut,
  })
  ;(table?.parentElement ?? list).append(ghost)
  const from = ghost.getBoundingClientRect()
  vanish(ghost, { x: left - from.left, y: top - from.top })
}

/** How many rows may leave on their own; past it the list is another list, and only the new one fades in. */
const LEAVERS = 12

const play = (list: HTMLElement, was: Layout, now: Layout): void => {
  const w = windowOf(list)
  const reach = w.bottom - w.top
  const moves: (() => void)[] = []
  for (const row of now.rows) {
    const to = now.spots.get(row)!
    const from = was.spots.get(row)
    if (!from) {
      if (seen(to.top, to.height, w)) moves.push(() => fadeIn(row))
      continue
    }
    if (!seen(to.top, to.height, w) && !seen(from.top, from.height, w)) continue
    const m = midway(row)
    const by = { x: from.left + m.x - to.left, y: from.top + m.y - to.top }
    if (Math.abs(by.x) >= 1 || Math.abs(by.y) >= 1) moves.push(() => void glide(row, by, reach))
  }
  for (const move of moves) move()
  const left = was.rows.filter((r) => !now.spots.has(r))
  if (left.length > LEAVERS || now.rows.length === 0) return
  for (const row of left) {
    const spot = was.spots.get(row)!
    if (!row.isConnected && seen(spot.top, spot.height, w)) fadeAway(row, spot, list)
  }
}

/** Glides the rows of a list to their new place whenever `on` changes and the rows did: one that stays moves there, a new one fades in and one that left fades out.
 * A table glides the rows of all its bodies. Rows are told apart by their element, and only what is on screen moves. */
export const useRows = (get: () => HTMLElement | null, on: unknown): void => {
  const was = useRef<Layout | null>(null)
  const find = useRef(get)
  useLayoutEffect(
    function glideRows() {
      const el = find.current()
      if (!el) return
      const before = was.current
      if (!before || sameRows(before.rows, rowsOf(el))) return
      const now = layoutOf(el)
      was.current = now
      if (before.rows.length > 0 && before.width === now.width && !prefersReducedMotion())
        play(el, before, now)
    },
    [on],
  )
  useLayoutEffect(function remeasure() {
    const el = find.current()
    if (!el || typeof ResizeObserver === 'undefined') return undefined
    const watch = new ResizeObserver(() => {
      was.current = layoutOf(el)
    })
    watch.observe(el)
    return () => watch.disconnect()
  }, [])
}
