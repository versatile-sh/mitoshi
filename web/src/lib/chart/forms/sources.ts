import type { TimeBucket } from '../buckets'
import type { ChartCell, ChartSource } from '../source'
import type {
  HeatGridProps,
  HistogramProps,
  RankBarsProps,
  ScatterProps,
  SeriesBand,
  SeriesMark,
  TimeSeriesProps,
  TreemapNode,
  TreemapProps,
} from './types'

const FROM_TO = [
  { label: 'From', kind: 'time' },
  { label: 'To', kind: 'time' },
] as const

/** The names of the events inside one bucket. */
export const marksIn = (marks: readonly SeriesMark[] | undefined, b: TimeBucket): string =>
  (marks ?? [])
    .filter((m) => m.t >= b.start && m.t < b.end)
    .map((m) => m.label)
    .join(', ')

type Edge = { label: string; values: readonly (number | null)[] }

const edgesOf = ({ label, low, high, top }: SeriesBand): Edge[] =>
  top === undefined
    ? [
        { label: `${label}, low`, values: low },
        { label: `${label}, high`, values: high },
      ]
    : [{ label: top, values: high }]

/** A row per bucket: its span, every series, the edges of the band and the events in it. */
export const seriesSource = (
  { label, kind, series, band, marks }: TimeSeriesProps,
  buckets: readonly TimeBucket[],
): ChartSource => {
  const lines: Edge[] = [...series, ...(band ? edgesOf(band) : [])]
  return {
    label,
    columns: [
      ...FROM_TO,
      ...lines.map((l) => ({ label: l.label, kind })),
      ...(marks?.length ? [{ label: 'Events', kind: 'text' as const }] : []),
    ],
    rows: buckets.map((b, i): ChartCell[] => [
      b.start,
      b.end,
      ...lines.map((l) => l.values[i] ?? null),
      ...(marks?.length ? [marksIn(marks, b)] : []),
    ]),
  }
}

/** The grid as it stands: a row per row, a column per column. */
export const gridSource = ({ label, rows, cols, values, kind }: HeatGridProps): ChartSource => ({
  label,
  columns: [{ label: '', kind: 'text' }, ...cols.map((c) => ({ label: c, kind }))],
  rows: rows.map((r, i): ChartCell[] => [r, ...cols.map((_, j) => values[i]?.[j] ?? null)]),
})

/** A row per span with how many fell in it and their share of all. */
export const histogramSource = ({ label, kind, bins }: HistogramProps): ChartSource => {
  const total = bins.reduce((n, b) => n + b.count, 0)
  return {
    label,
    columns: [
      { label: 'From', kind },
      { label: 'To', kind },
      { label: 'Count', kind: 'count' },
      { label: 'Share', kind: 'percent' },
    ],
    rows: bins.map((b) => [b.from, b.to, b.count, total > 0 ? (b.count / total) * 100 : 0]),
  }
}

/** A row per point with both of its values. */
export const scatterSource = ({ label, x, y, points }: ScatterProps): ChartSource => ({
  label,
  columns: [{ label: 'Name', kind: 'text' }, x, y],
  rows: points.map((p) => [p.label, p.x, p.y]),
})

/** A row per part, a group before the parts inside it. */
export const treemapSource = ({ label, kind, nodes }: TreemapProps): ChartSource => {
  const whole = nodes.reduce((sum, n) => sum + n.value, 0)
  const row = (n: TreemapNode, within: string): ChartCell[] => [
    n.label,
    within,
    n.value,
    whole > 0 ? (n.value / whole) * 100 : 0,
  ]
  return {
    label,
    columns: [
      { label: 'Name', kind: 'text' },
      { label: 'Within', kind: 'text' },
      { label: 'Value', kind },
      { label: 'Share', kind: 'percent' },
    ],
    rows: nodes.flatMap((n) => [row(n, ''), ...(n.children ?? []).map((c) => row(c, n.label))]),
  }
}

/** A row per name with its value and its note. */
export const rankSource = ({ label, kind, rows }: RankBarsProps): ChartSource => {
  const noted = rows.some((r) => r.note)
  return {
    label,
    columns: [
      { label: 'Name', kind: 'text' },
      { label: 'Value', kind },
      ...(noted ? [{ label: 'Note', kind: 'text' as const }] : []),
    ],
    rows: rows.map((r): ChartCell[] => [r.label, r.value, ...(noted ? [r.note ?? ''] : [])]),
  }
}
