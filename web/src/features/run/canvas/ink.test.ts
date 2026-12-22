import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../../model/types'
import { buildChart } from '../chart'
import { entriesOf, stopsOf, topsOf } from '../timeline'
import { job, view } from '../testViews'
import { barHeight, boxPath, hitIn, inkOf, waitShows, type Plot, type Scene } from './ink'
import { planOf } from './plan'
import { stripOf, timedPieces } from './strip'

const moment = (second: number): string =>
  `2026-12-18T00:0${Math.floor(second / 60)}:${String(second % 60).padStart(2, '0')}Z`

const step = (number: number, from: number, duration_s: number, over: Partial<StepView> = {}): StepView => ({
  number,
  name: `Run step-${number}`,
  status: 'completed',
  conclusion: 'success',
  started_at: moment(from),
  duration_s,
  pct_of_job: 0,
  kind: 'test',
  ...over,
})

const ran = (id: number, from: number, duration_s: number, over: Partial<JobView> = {}): JobView =>
  job({
    id,
    name: `job ${id}`,
    conclusion: 'success',
    started_at: moment(from),
    duration_s,
    step_views: [step(1, from, duration_s)],
    ...over,
  })

const sceneOf = (jobs: JobView[], over: Partial<Scene> = {}): Scene => {
  const chart = buildChart(view(jobs, 'completed'), 0, true)
  const { boxes } = planOf(jobs, { nodes: [], edges: [] })
  const entries = entriesOf(chart, boxes, { groups: { open: [], shut: [] }, steps: new Set() })
  return {
    entries,
    atFirst: [],
    strips: new Map(jobs.map((j) => [j.id, stripOf(j, undefined, 0, 0)])),
    path: stopsOf(chart, entries),
    span: chart.span,
    now: null,
    waits: true,
    picked: null,
    ...over,
  }
}

const usual: Plot = { px: 10, from: 0, width: 1000, row: 40, above: 0, dot: 1 }

const draw = (scene: Scene, plot: Plot = usual) =>
  inkOf(scene, topsOf(scene.entries, 40), { first: 0, last: scene.entries.length }, plot, (id) => {
    const strip = scene.strips.get(id)
    return strip ? timedPieces(strip, plot.px) : []
  })

const boxes = (path: string | undefined): number => (path?.match(/M/g) ?? []).length

const hit = (scene: Scene, row: number, x: number, plot: Plot = usual) => {
  const entry = scene.entries[row]
  if (!entry) throw new Error('no such row')
  return hitIn(scene, entry, x, plot, (id) => {
    const strip = scene.strips.get(id)
    return strip ? timedPieces(strip, plot.px) : []
  })
}

describe('the height of a bar', () => {
  it('follows the row, leaves a gap and never goes away', () => {
    expect([3, 6, 12, 40, 72].map(barHeight)).toEqual([2, 5, 6.4, 12, 28])
  })
})

describe('a box of a path', () => {
  it('is sharp when it is small and round when it is large', () => {
    expect(boxPath(1, 2, 30, 4)).toBe('M1 2h30v4h-30z')
    expect(boxPath(0, 0, 40, 16)).toContain('q')
  })
})

describe('the drawing of a timeline', () => {
  it('has one path for each colour, however many jobs there are', () => {
    const jobs = Array.from({ length: 30 }, (_, i) => ran(i + 1, i, 10))
    const { paths } = draw(sceneOf(jobs, { waits: false }))
    expect([...paths.keys()]).toEqual(['work'])
    expect(boxes(paths.get('work'))).toBe(30)
  })

  it('leaves out what is beside the panel', () => {
    const scene = sceneOf([ran(1, 0, 10), ran(2, 60, 10)])
    expect(boxes(draw(scene, { ...usual, from: 30, width: 200 }).paths.get('work'))).toBe(0)
    expect(boxes(draw(scene, { ...usual, from: 55, width: 200 }).paths.get('work'))).toBe(1)
  })

  it('draws only the rows it is asked for', () => {
    const scene = sceneOf(Array.from({ length: 30 }, (_, i) => ran(i + 1, i, 10)))
    const { paths } = inkOf(scene, topsOf(scene.entries, 40), { first: 4, last: 9 }, usual, (id) => {
      const strip = scene.strips.get(id)
      return strip ? timedPieces(strip, 10) : []
    })
    expect(boxes(paths.get('work'))).toBe(5)
  })

  it('keeps a short failure wide enough to see', () => {
    const failed = ran(1, 0, 60, {
      step_views: [step(1, 0, 59), step(2, 59, 1, { conclusion: 'failure' })],
    })
    const { paths } = draw(sceneOf([failed]), { ...usual, px: 1, row: 5 })
    expect(paths.get('fail')).toMatch(/^M\S+ \S+h5v/)
  })

  it('says the name of a step on its piece once the row is tall and the piece is wide', () => {
    const scene = sceneOf([ran(1, 0, 60, { step_views: [step(1, 0, 40), step(2, 41, 2)] })])
    expect(draw(scene).words).toEqual([])
    const { words } = draw(scene, { ...usual, row: 60 })
    expect(words.map((w) => w.text)).toEqual(['step-1'])
  })

  it('joins the jobs of the longest path with a line that changes rows', () => {
    const scene = sceneOf([
      ran(1, 0, 10, { critical: true }),
      ran(2, 0, 4),
      ran(3, 10, 20, { critical: true }),
    ])
    expect(boxes(draw(scene).paths.get('crit'))).toBe(3)
  })
})

describe('what is under the pointer', () => {
  const failing = ran(1, 10, 50, {
    created_at: moment(0),
    queue_s: 10,
    step_views: [step(1, 10, 20), step(2, 30, 1, { conclusion: 'failure' }), step(3, 31, 29)],
  })

  it('is the piece at that time, or nothing in an empty place', () => {
    const scene = sceneOf([failing])
    expect(hit(scene, 0, 150)).toMatchObject({ on: 'piece', job: 1, piece: { key: 1 } })
    expect(hit(scene, 0, 700)).toBeNull()
  })

  it('prefers a thin failure to its neighbours', () => {
    expect(hit(sceneOf([failing]), 0, 306)).toMatchObject({ on: 'piece', piece: { tone: 'fail' } })
  })

  it('is the wait for a runner while that is shown', () => {
    expect(hit(sceneOf([failing]), 0, 40)).toMatchObject({ on: 'wait', left: 0, right: 100 })
    expect(hit(sceneOf([failing], { waits: false }), 0, 40)).toBeNull()
  })

  it('is a folded matrix as a whole', () => {
    const scene = sceneOf([
      ran(1, 0, 10, { name: 'test (1)', group: 'test' }),
      ran(2, 5, 30, { name: 'test (2)', group: 'test' }),
    ])
    expect(hit(scene, 0, 200)).toMatchObject({ on: 'group', left: 0, right: 350 })
  })
})

describe('a wait for a runner', () => {
  it('shows when it is wide enough to see', () => {
    const chart = buildChart(
      view([ran(1, 5, 50, { created_at: moment(0), queue_s: 5 })], 'completed'),
      0,
      true,
    )
    const row = chart.rows.get(1)
    expect(row && [waitShows(row, 1), waitShows(row, 0.2)]).toEqual([true, false])
  })
})
