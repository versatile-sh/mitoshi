import { describe, expect, it } from 'vite-plus/test'
import type { JobView, StepView } from '../../../model/types'
import { buildChart } from '../chart'
import { entriesOf, stopsOf, topsOf } from '../timeline'
import { job, view } from '../testViews'
import { barsIn, boxOfPiece, boxPath, hitIn, inkOf, pathIn, waitShows, type Plot, type Scene } from './ink'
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
    why: new Map(),
    picked: null,
    fonts: 0,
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

const piecesIn =
  (scene: Scene, { px }: Plot) =>
  (id: number) => {
    const strip = scene.strips.get(id)
    return strip ? timedPieces(strip, px) : []
  }

const hit = (scene: Scene, row: number, x: number, y = 20, plot: Plot = usual) =>
  hitIn(scene, topsOf(scene.entries, 40), row, { x, y }, plot, piecesIn(scene, plot))

describe('the bars of a job in its row', () => {
  it('have room for the name of a step also in the lowest row that says all, and under a name on a phone', () => {
    expect(barsIn(30).bar).toBeGreaterThanOrEqual(15)
    expect(barsIn(48, 26).bar).toBeGreaterThanOrEqual(15)
  })

  it('follow the row, leave a gap and never go away', () => {
    expect([3, 6, 12, 30, 48, 72].map((row) => barsIn(row).bar)).toEqual([2, 5, 6.4, 16, 22, 30])
  })

  it('never reach the line of the longest path at its foot, nor the name of the job above', () => {
    const heights = Array.from({ length: 57 }, (_, i) => i + 16)
    const wide = heights.map((height) => [height, 0] as const)
    const phone = heights.filter((h) => h >= 22).map((h) => [h, h < 40 ? 14 : 26] as const)
    for (const [row, above] of [...wide, ...phone]) {
      const { middle, bar, loud } = barsIn(row, above)
      expect(middle + loud / 2).toBeLessThan(pathIn(row))
      expect(middle - loud / 2).toBeGreaterThanOrEqual(above)
      expect(loud).toBeGreaterThanOrEqual(bar)
    }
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
    expect(draw(scene, { ...usual, row: 24 }).words).toEqual([])
    const { words } = draw(scene)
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

describe('the words beside the bars', () => {
  const broken = ran(1, 40, 20, {
    created_at: moment(0),
    queue_s: 40,
    conclusion: 'failure',
    step_views: [step(1, 40, 19), step(2, 59, 1, { conclusion: 'failure' })],
  })
  const scene = sceneOf([broken])
  const { words } = draw(scene)
  const pointed = (x: number, y: number) =>
    hitIn(scene, topsOf(scene.entries, 40), 0, { x, y }, usual, piecesIn(scene, usual), words)

  it('lead to what they tell of: the step that broke, or the wait', () => {
    const word = words.find((w) => w.tone === 'broken')
    if (!word) throw new Error('nothing names the broken step')
    expect(word.text).toBe('step-2 failed')
    const { x, width } = word
    expect(pointed(x + width - 4, word.y)).toMatchObject({ on: 'piece', x, width, piece: { key: 2 } })
    expect(pointed(x + width - 4, word.y + 14)).toBeNull()
  })

  it('leave the line of a wait open where they stand in it', () => {
    expect(words.map((w) => w.tone)).toEqual(['work', 'wait', 'broken'])
    expect(boxes(draw(scene).paths.get('wait'))).toBe(2)
    expect(boxes(draw(scene, { ...usual, row: 24 }).paths.get('wait'))).toBe(1)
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
    expect(hit(scene, 0, 150)).toMatchObject({ on: 'piece', job: { id: 1 }, piece: { key: 1 } })
    expect(hit(scene, 0, 700)).toBeNull()
  })

  it('is nothing on the name above the bars', () => {
    const phone = { ...usual, row: 48, above: 26 }
    expect(hit(sceneOf([failing]), 0, 150, 12, phone)).toBeNull()
    expect(hit(sceneOf([failing]), 0, 150, 34, phone)).toMatchObject({ on: 'piece' })
  })

  it('prefers a thin failure to its neighbours', () => {
    expect(hit(sceneOf([failing]), 0, 306)).toMatchObject({ on: 'piece', piece: { tone: 'fail' } })
  })

  it('is the wait for a runner while that is shown', () => {
    expect(hit(sceneOf([failing]), 0, 40)).toMatchObject({ on: 'wait', seconds: 10, x: 0, width: 99 })
    expect(hit(sceneOf([failing], { waits: false }), 0, 40)).toBeNull()
  })

  describe('in a folded matrix', () => {
    const legs = [
      ran(1, 0, 10, { name: 'test (1)', group: 'test' }),
      ran(2, 5, 30, { name: 'test (2)', group: 'test' }),
    ]

    it('is the job whose line is there', () => {
      const scene = sceneOf(legs)
      expect(hit(scene, 0, 80, 12)).toMatchObject({ on: 'piece', job: { id: 1 } })
      expect(hit(scene, 0, 80, 28)).toMatchObject({ on: 'piece', job: { id: 2 } })
    })

    it('is the matrix as a whole where that job has nothing', () => {
      expect(hit(sceneOf(legs), 0, 200, 12)).toMatchObject({ on: 'group', x: 0, width: 349 })
    })

    it('is the matrix as a whole when its lines are too close to tell', () => {
      const many = Array.from({ length: 60 }, (_, i) =>
        ran(i + 1, 0, 10, { name: `test (${i})`, group: 'test' }),
      )
      expect(hit(sceneOf(many), 0, 50, 30)).toMatchObject({ on: 'group' })
    })
  })
})

describe('the box of a piece', () => {
  it('is where the piece is drawn, and none once it is gone', () => {
    const scene = sceneOf([ran(1, 0, 10), ran(2, 10, 20)])
    const tops = topsOf(scene.entries, 40)
    const at = (id: number, key: number) =>
      boxOfPiece(scene, tops, 1, { job: id, key }, usual, piecesIn(scene, usual))
    const box = at(2, 1)
    expect(box && boxPath(box.x, box.y, box.width, box.height)).toBe(
      inkOf(scene, tops, { first: 1, last: 2 }, usual, piecesIn(scene, usual)).paths.get('work'),
    )
    expect(at(2, 9)).toBeNull()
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
