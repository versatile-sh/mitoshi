import type { Range } from '../lib/match'
import type { PaletteItem } from './Palette'

/** Where something stands in the list: under so many results and so many headings. */
export type Place = { index: number; heads: number }

export type PaletteRow = Place & { item: PaletteItem }

export type PaletteHead = Place & { text: string }

/** The rows that are drawn before the list moves: more than the tallest card shows. */
export const FIRST_ROWS = 20

const byId = (a: PaletteRow, b: PaletteRow): number => (a.item.id < b.item.id ? -1 : 1)

/** Where every result and every heading stands. The rows come in an order that never changes, so that a new ranking moves an element and never replaces it. */
export const rowsOf = (items: readonly PaletteItem[]): { rows: PaletteRow[]; heads: PaletteHead[] } => {
  const rows: PaletteRow[] = []
  const heads: PaletteHead[] = []
  let group: string | undefined
  for (const [index, item] of items.entries()) {
    if (item.group !== undefined && item.group !== group)
      heads.push({ text: item.group, index, heads: heads.length })
    group = item.group
    rows.push({ item, index, heads: heads.length })
  }
  return { rows: rows.toSorted(byId), heads }
}

const NEAR = 20

/** Whether a match stands so far into a text that the row may cut it off before the match. */
export const isFar = (now: readonly Range[]): boolean => now.some(([start]) => start > NEAR)

/** A piece of a shown text. Its line was there before, grows now under letters just typed, or shrinks under letters taken back. */
export type Piece = { key: string; text: string; line: 'none' | 'kept' | 'grows' | 'shrinks' }

const covers = (ranges: readonly Range[], at: number): boolean =>
  ranges.some(([start, end]) => start <= at && at < end)

const lineAt = (at: number, now: readonly Range[], was: readonly Range[]): Piece['line'] => {
  const before = covers(was, at)
  if (covers(now, at)) return before ? 'kept' : 'grows'
  return before ? 'shrinks' : 'none'
}

/** Cuts a text where its underline changes: `now` is what the typed text matches, `was` what the one before it matched. */
export const piecesOf = (text: string, now: readonly Range[], was: readonly Range[]): Piece[] => {
  const cuts = [...new Set([0, ...now.flat(), ...was.flat()])]
    .filter((at) => at < text.length)
    .toSorted((a, b) => a - b)
  const all: Piece[] = []
  for (const [i, start] of cuts.entries()) {
    const line = lineAt(start, now, was)
    const piece = text.slice(start, cuts[i + 1])
    const last = all.at(-1)
    if (last?.line === line) last.text += piece
    else all.push({ key: `${line}:${start}`, text: piece, line })
  }
  return all
}
