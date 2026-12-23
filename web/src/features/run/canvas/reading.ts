import { textWidth } from '../../../lib/chart/textWidth'
import type { RunCaches } from '../../performance/cacheUses'
import type { Faults } from './faults'
import type { Face } from './fold'
import { columnWidth, EDGE, isMoving, notesOf, timeOfNode } from './node'
import type { Box } from './plan'
import { detailAt, TEXT_SCALES, textScale, type Detail } from './viewport'

const NAME_FONT = "600 13px 'Noto Sans'"

const FIGURE_FONT = "12px 'JetBrains Mono'"

const ANY_TIME = '59m 59s'

const ICON = 14

const GAP = 8

const FOLD = 28

const MISS = 36

const figure = (text: string): number => textWidth(text, FIGURE_FONT)

/** What the line of a name takes at its own size with the whole name on it, by how much of the node is drawn. */
const lineOf = (box: Face, caches: RunCaches | undefined): Record<Detail, number> => {
  const name = ICON + GAP + textWidth(box.name, NAME_FONT)
  const number = GAP * 2 + figure(String(box.legs.length))
  const fold = box.fold ? FOLD + number : 0
  const count = box.fold || box.legs.length === 1 ? 0 : number
  const isOver = box.legs.every((l) => l.job.status === 'completed')
  const time = GAP + Math.max(figure(timeOfNode(box, 0)), isOver ? 0 : figure(ANY_TIME))
  const miss = notesOf(box, caches, 0).miss > 0 ? MISS : 0
  return { all: name + fold + count + time, most: name + fold + time, names: name + miss }
}

/** The least scale from which on every name of a run is whole, so that a reader who zooms in from there finds none cut. A name too long for its node at its own size does not count: no scale shows it. */
export const readableScale = (boxes: readonly Face[], caches: RunCaches | undefined): number => {
  const hasRows = boxes.some((b) => b.rows.length > 0)
  const lines = boxes
    .map((b) => ({ takes: lineOf(b, caches), room: columnWidth(b) - EDGE * 2 - 1 }))
    .filter((l) => l.takes.all <= l.room)
  const isWhole = (detail: Detail, text: number): boolean =>
    !(hasRows && detail === 'names') && lines.every((l) => l.takes[detail] * text <= l.room)
  const cut = TEXT_SCALES.findLastIndex((z, i) => {
    const nearest = (TEXT_SCALES[i + 1] ?? 1) * 0.998
    return !isWhole(detailAt(z), textScale(z)) || !isWhole(detailAt(nearest), textScale(z))
  })
  return TEXT_SCALES[cut + 1] ?? 1
}

/** The box to begin at where a run is too large to be read whole: where it went wrong first, else one that runs, else the first of the longest path. */
export const firstToRead = (boxes: readonly Box[], faults: Faults): string | undefined => {
  const [wrong] = faults.first
  if (wrong !== undefined) return wrong
  const first = boxes.find(isMoving) ?? boxes.find((b) => b.legs.some((l) => l.job.critical)) ?? boxes[0]
  return first?.id
}
