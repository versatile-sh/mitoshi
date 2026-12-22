import type { TimeBucket } from '../buckets'
import type { Axis, AxisKind } from '../chartKit'

/** One named line, area, bar or stack segment: a value per bucket, null where nothing was measured; `color` is a CSS value. */
export type Series = { key: string; label: string; color: string; values: (number | null)[] }

export type SeriesForm = 'line' | 'area' | 'bars' | 'stack'

export type SeriesBand = { label: string; low: (number | null)[]; high: (number | null)[] }

export type SeriesLimit = { value: number; label: string }

export type SeriesMark = { t: number; label: string }

export type TimeSeriesProps = {
  label: string
  axis: Axis
  size: number
  series: Series[]
  form: SeriesForm
  kind: AxisKind
  band?: SeriesBand | undefined
  limit?: SeriesLimit | undefined
  marks?: SeriesMark[] | undefined
  picked?: TimeBucket | undefined
  onPick?: ((bucket: TimeBucket) => void) | undefined
}

export type HeatGridProps = {
  label: string
  rows: string[]
  cols: string[]
  values: (number | null)[][]
  kind: AxisKind
  onPick?: ((row: number, col: number) => void) | undefined
}

export type ScatterAxis = { kind: AxisKind; label: string }

export type ScatterPoint = {
  id: string
  x: number
  y: number
  r?: number
  color: string
  label: string
  to?: string
}

/** `named` writes the label of each point beside it where there is room. */
export type ScatterProps = {
  label: string
  x: ScatterAxis
  y: ScatterAxis
  points: ScatterPoint[]
  named?: boolean | undefined
}

export type TreemapNode = {
  id: string
  label: string
  value: number
  color: string
  to?: string
  children?: TreemapNode[]
}

export type TreemapProps = {
  label: string
  kind: AxisKind
  nodes: TreemapNode[]
  onPick?: ((id: string) => void) | undefined
}

export type HistogramBin = { from: number; to: number; count: number; color?: string }

export type HistogramProps = { label: string; kind: AxisKind; bins: HistogramBin[] }

export type RankRow = { id: string; label: string; value: number; note?: string; color?: string; to?: string }

/** `onPick` makes a row without a link a button that narrows what stands beside it; `picked` are the ids it narrows to now. */
export type RankBarsProps = {
  label: string
  kind: AxisKind
  rows: RankRow[]
  picked?: readonly string[] | undefined
  onPick?: ((id: string) => void) | undefined
}
