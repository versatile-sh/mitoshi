import { describe, expect, it } from 'vite-plus/test'
import { gridSource, histogramSource, marksIn, rankSource, seriesSource, treemapSource } from './sources'

const HOUR = 3_600_000
const buckets = [0, 1].map((i) => ({ start: i * HOUR, end: (i + 1) * HOUR }))

describe('marksIn', () => {
  it('names the events of a bucket, its start included and its end not', () => {
    const marks = [
      { t: 0, label: 'deploy' },
      { t: HOUR - 1, label: 'v2' },
      { t: HOUR, label: 'later' },
    ]
    expect(marksIn(marks, buckets[0]!)).toBe('deploy, v2')
    expect(marksIn(undefined, buckets[0]!)).toBe('')
  })
})

describe('seriesSource', () => {
  const base = {
    label: 'Run duration',
    axis: { from: 0, to: 2 * HOUR },
    size: HOUR,
    form: 'line' as const,
    kind: 'seconds' as const,
    series: [{ key: 'p50', label: 'Median', color: 'red', values: [1, null] }],
  }

  it('is a row per bucket with a column per series', () => {
    const { columns, rows } = seriesSource(base, buckets)
    expect(columns.map((c) => c.label)).toEqual(['From', 'To', 'Median'])
    expect(rows).toEqual([
      [0, HOUR, 1],
      [HOUR, 2 * HOUR, null],
    ])
  })

  it('has both edges of the band and the events', () => {
    const { columns, rows } = seriesSource(
      {
        ...base,
        band: { label: 'Median to p95', low: [1, 2], high: [3] },
        marks: [{ t: 5, label: 'deploy' }],
      },
      buckets,
    )
    expect(columns.slice(3).map((c) => c.label)).toEqual([
      'Median to p95, low',
      'Median to p95, high',
      'Events',
    ])
    expect(rows.map((r) => r.slice(3))).toEqual([
      [1, 3, 'deploy'],
      [2, null, ''],
    ])
  })
})

describe('a band that starts at a series', () => {
  it('adds its upper edge alone, under the name of that edge', () => {
    const { columns, rows } = seriesSource(
      {
        label: 'Run duration',
        axis: { from: 0, to: HOUR },
        size: HOUR,
        form: 'line',
        kind: 'seconds',
        series: [{ key: 'p50', label: 'Median', color: 'red', values: [1] }],
        band: { label: 'Median to p95', top: 'p95', low: [1], high: [3] },
      },
      buckets.slice(0, 1),
    )
    expect(columns.map((c) => c.label)).toEqual(['From', 'To', 'Median', 'p95'])
    expect(rows).toEqual([[0, HOUR, 1, 3]])
  })
})

describe('the other forms', () => {
  it('keeps the shape of a grid', () => {
    const { columns, rows } = gridSource({
      label: 'Runs',
      rows: ['Mon', 'Tue'],
      cols: ['00', '01'],
      values: [[1, null]],
      kind: 'count',
    })
    expect(columns.map((c) => c.label)).toEqual(['', '00', '01'])
    expect(rows).toEqual([
      ['Mon', 1, null],
      ['Tue', null, null],
    ])
  })

  it('gives the share of each span, also when nothing was counted', () => {
    const bins = [
      { from: 0, to: 60, count: 3 },
      { from: 60, to: 120, count: 1 },
    ]
    expect(histogramSource({ label: 'Runs', kind: 'seconds', bins }).rows.map((r) => r[3])).toEqual([75, 25])
    const none = bins.map(({ from, to }) => ({ from, to, count: 0 }))
    expect(histogramSource({ label: 'Runs', kind: 'seconds', bins: none }).rows.map((r) => r[3])).toEqual([
      0, 0,
    ])
  })

  it('puts the parts of a group after the group', () => {
    const { rows } = treemapSource({
      label: 'Cost',
      kind: 'usd',
      nodes: [
        {
          id: 'a',
          label: 'vtc',
          value: 3,
          color: 'red',
          children: [{ id: 'b', label: 'ci', value: 3, color: 'red' }],
        },
        { id: 'c', label: 'vxc', value: 1, color: 'red' },
      ],
    })
    expect(rows).toEqual([
      ['vtc', '', 3, 75],
      ['ci', 'vtc', 3, 75],
      ['vxc', '', 1, 25],
    ])
  })

  it('has a column for notes only when a row has one', () => {
    const row = { id: 'a', label: 'ci', value: 3 }
    expect(rankSource({ label: 'Jobs', kind: 'count', rows: [row] }).columns).toHaveLength(2)
    expect(
      rankSource({ label: 'Jobs', kind: 'count', rows: [{ ...row, note: '3 runs' }, row] }).rows,
    ).toEqual([
      ['ci', 3, '3 runs'],
      ['ci', 3, ''],
    ])
  })
})
