import type { ReactNode } from 'react'
import type { TimeBucket } from '../buckets'
import type { Axis, AxisKind } from '../chartKit'

/** One named line, area, bar or stack segment: a value per bucket, null where nothing was measured; `color` is a CSS value.
 * `total` is its figure over the whole range, said in a legend, and `tip` what its name says on hover. `before` is for the values of an earlier period: a thin dotted line over the rest, put last, that leaves with the series it is `of`. */
export type Series = {
  key: string
  label: string
  color: string
  values: (number | null)[]
  total?: string | undefined
  tip?: string | undefined
  before?: boolean | undefined
  of?: string | undefined
}

export type SeriesForm = 'line' | 'area' | 'bars' | 'stack'

/** `top` names the upper edge alone, for a band that starts at a series of the chart: a tooltip and a table then say the lower edge once. */
export type SeriesBand = {
  label: string
  low: (number | null)[]
  high: (number | null)[]
  top?: string | undefined
}

export type SeriesLimit = { value: number; label: string }

export type SeriesMark = { t: number; label: string }

/** `floor` is the least top of the value axis, so a tiny value does not fill the plot; `note` is what the tooltip adds about a bucket.
 * `named` writes the name of each line and the value it ends with beside its end, in place of a legend above. */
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
  named?: boolean | undefined
  floor?: number | undefined
  note?: ((index: number) => string | null | undefined) | undefined
  picked?: TimeBucket | undefined
  onPick?: ((bucket: TimeBucket) => void) | undefined
}

/** `bounds` are the limits of the shades, for times with a long tail; without them the hue grows with the value. */
export type HeatGridProps = {
  label: string
  rows: string[]
  cols: string[]
  values: (number | null)[][]
  kind: AxisKind
  bounds?: readonly number[] | undefined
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
  legend?: ReactNode
}

/** `short` is the part of a name that tells it apart, for a box without room for the whole name. */
export type TreemapNode = {
  id: string
  label: string
  short?: string
  value: number
  color: string
  to?: string
  children?: TreemapNode[]
}

/** `say` writes a value; without it the value is written as its kind asks. */
export type TreemapProps = {
  label: string
  kind: AxisKind
  say?: ((v: number) => string) | undefined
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
