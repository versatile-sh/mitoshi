import { measured } from './exact'
import { squarify, type Box } from './squarify'
import { fitText, textWidth } from '../textWidth'
import type { TreemapNode } from './types'

/** The most boxes one level draws; the tail is one box that says how many it holds. */
export const TREEMAP_MAX = 60

/** The height of the line that names a group above its children. */
export const GROUP_HEAD = 20

const GROUP_LEAST = { w: 56, h: 52 }

export type Tile = {
  id: string
  label: string
  short?: string
  value: number
  color: string
  to?: string
  group: boolean
  within?: string
  box: Box
}

const REST = '__rest'

const live = (nodes: readonly TreemapNode[]): TreemapNode[] =>
  nodes.filter((n) => measured(n.value) && n.value > 0).toSorted((a, b) => b.value - a.value)

const capped = (nodes: TreemapNode[], prefix: string): TreemapNode[] => {
  if (nodes.length <= TREEMAP_MAX) return nodes
  const tail = nodes.slice(TREEMAP_MAX - 1)
  return [
    ...nodes.slice(0, TREEMAP_MAX - 1),
    {
      id: `${prefix}${REST}`,
      label: `${tail.length} more`,
      value: tail.reduce((sum, n) => sum + n.value, 0),
      color: 'var(--muted)',
    },
  ]
}

const inset = (b: Box, head: number): Box => ({
  x: b.x + 2,
  y: b.y + head,
  w: Math.max(0, b.w - 4),
  h: Math.max(0, b.h - head - 2),
})

const tileOf = (n: TreemapNode, box: Box, group: boolean, within?: string): Tile => ({
  id: n.id,
  label: n.label,
  value: n.value,
  color: n.color,
  group,
  box,
  ...(n.short ? { short: n.short } : {}),
  ...(n.to ? { to: n.to } : {}),
  ...(within ? { within } : {}),
})

/** Every box of a treemap from the largest on, a group before its children; a group too small to name its parts is one box. */
export const tilesOf = (nodes: readonly TreemapNode[], w: number, h: number): Tile[] => {
  const tops = capped(live(nodes), '')
  const boxes = squarify(
    tops.map((n) => n.value),
    { x: 0, y: 0, w, h },
  )
  return tops.flatMap((n, i) => {
    const box = boxes[i]!
    const parts = capped(live(n.children ?? []), `${n.id}/`)
    if (parts.length === 0 || box.w < GROUP_LEAST.w || box.h < GROUP_LEAST.h) return [tileOf(n, box, false)]
    const inner = squarify(
      parts.map((c) => c.value),
      inset(box, GROUP_HEAD),
    )
    return [tileOf(n, box, true)].concat(parts.map((c, j) => tileOf(c, inner[j]!, false, n.label)))
  })
}

/** The name of a box in the room it has: whole, else the part that tells it apart, else cut. */
export const nameIn = (tile: Pick<Tile, 'label' | 'short'>, room: number, font: string): string =>
  fitText(tile.short && textWidth(tile.label, font) > room ? tile.short : tile.label, room, font)

/** The innermost box under a pixel, -1 outside all of them. */
export const tileAt = (tiles: readonly Tile[], x: number, y: number): number =>
  tiles.findLastIndex(({ box }) => x >= box.x && x < box.x + box.w && y >= box.y && y < box.y + box.h)

/** Whether a box is the folded tail, which no page can open. */
export const isRest = (id: string): boolean => id.endsWith(REST)
