import { CHAR_PX } from '../chartKit'
import { measured } from './exact'

/** The most rows and columns a heat grid draws; the rest is counted beside it. */
export const HEAT_MAX = { rows: 60, cols: 96 } as const

const STRIDES = [1, 2, 3, 4, 6, 8, 12, 24, 48, 96]

const LABEL_GAP = 12

/** Every how many columns a name fits under its own: the same step all the way, so the eye can count. */
export const strideOf = (labels: readonly string[], slotPx: number): number => {
  const need = Math.max(0, ...labels.map((l) => l.length)) * CHAR_PX + LABEL_GAP
  return STRIDES.find((s) => s * slotPx >= need) ?? STRIDES[STRIDES.length - 1]!
}

/** Which edges of a row of spans are named: one step all the way from the first, and the last one too when it is open, where a name that would touch it gives way. */
export const namedEdges = (labels: readonly string[], slotPx: number, open: boolean): number[] => {
  const stride = strideOf(labels, slotPx)
  const last = labels.length - 1
  return labels.flatMap((_, i) =>
    (open && i === last) || (i % stride === 0 && (!open || last - i >= stride)) ? [i] : [],
  )
}

/** Where the name of a column starts: centred under its cell while it fits there, else at the edge of the cell so two names never touch, and never past the plot. */
export const labelLeft = (index: number, label: string, slotPx: number, widthPx: number): number => {
  const own = label.length * CHAR_PX
  const left = own <= slotPx ? (index + 0.5) * slotPx - own / 2 : index * slotPx
  return Math.min(Math.max(0, left), Math.max(0, widthPx - own))
}

/** The largest measured value of a grid, zero when there is none. */
export const peakOf = (values: readonly (readonly (number | null)[])[]): number =>
  values.reduce((m, row) => row.reduce<number>((n, v) => (measured(v) ? Math.max(n, v) : n), m), 0)

const FAINT = 0.14

/** How strong a cell is painted: nothing for zero, then from a trace up to the full hue at the peak. */
export const shade = (v: number, peak: number): number =>
  v <= 0 || peak <= 0 ? 0 : FAINT + (1 - FAINT) * Math.min(1, v / peak)

/** How strong a cell is painted by the first of `bounds` it stays within, the full hue being past the last one: for times, where one very long wait would leave all the others in the same shade. */
export const shadeWithin = (v: number, bounds: readonly number[]): number => {
  const at = bounds.findIndex((b) => v <= b)
  const step = ((at === -1 ? bounds.length : at) + 1) / (bounds.length + 1)
  return v <= 0 ? 0 : shade(step ** 1.7, 1)
}

export type Cell = { row: number; col: number }

/** The cell a key moves to: arrows to a neighbour, Home and End along the row; null for any other key. */
export const cellStep = (key: string, at: Cell, rows: number, cols: number): Cell | null => {
  const col = (c: number): Cell => ({ row: at.row, col: Math.min(cols - 1, Math.max(0, c)) })
  const row = (r: number): Cell => ({ row: Math.min(rows - 1, Math.max(0, r)), col: at.col })
  switch (key) {
    case 'ArrowLeft':
      return col(at.col - 1)
    case 'ArrowRight':
      return col(at.col + 1)
    case 'ArrowUp':
      return row(at.row - 1)
    case 'ArrowDown':
      return row(at.row + 1)
    case 'Home':
      return col(0)
    case 'End':
      return col(cols - 1)
    default:
      return null
  }
}

/** The first cell that holds the peak, where reading a grid starts. */
export const hottest = (values: readonly (readonly (number | null)[])[]): Cell => {
  const peak = peakOf(values)
  const row = Math.max(
    0,
    values.findIndex((r) => r.includes(peak)),
  )
  return { row, col: Math.max(0, values[row]?.indexOf(peak) ?? 0) }
}
