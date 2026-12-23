import { describe, expect, it } from 'vite-plus/test'
import type { StepView } from '../../../model/types'
import { CHAR_PX } from '../../../lib/chart/chartKit'
import { buildChart, type JobRow } from '../chart'
import { job, view } from '../testViews'
import type { Mark } from './ink'
import { causeOfWait, linePast, wordsOfRow } from './words'

const step = (number: number, name: string): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion: 'success',
  duration_s: 10,
  pct_of_job: 0,
  kind: 'test',
})

const ran = job({ id: 1, started_at: '2026-12-18T00:00:00Z' })

const rowOf = (of = ran): JobRow => {
  const row = buildChart(view([of], 'completed'), 0, true).rows.get(of.id)
  if (!row) throw new Error('the job has no row')
  return row
}

type On<K extends Mark['on']> = Extract<Mark, { on: K }>

const piece = (x: number, width: number, ...steps: StepView[]): On<'piece'> => ({
  on: 'piece',
  tone: 'work',
  job: ran,
  piece: { key: 1, tone: 'work', seconds: 10, from: 0, steps, use: null },
  x,
  y: 10,
  width,
  height: 16,
})

const wait = (x: number, width: number, of = ran): On<'wait'> => ({
  on: 'wait',
  tone: 'wait',
  job: of,
  seconds: 41,
  x,
  y: 17,
  width,
  height: 2,
})

const place = { width: 1000, y: 18, snap: Math.round }

const LONG = '41s waiting for a runner'

const SHORT = '41s waiting'

const TIME = '41s'

const wide = (text: string): number => Math.ceil(text.length * CHAR_PX) + 1

describe('the words of a piece', () => {
  it('are the name of its step where it has the room', () => {
    const { words } = wordsOfRow(rowOf(), [piece(100, 80, step(1, 'Run Test the shop'))], undefined, place)
    expect(words).toEqual([{ x: 106, y: 18, width: 68, tone: 'work', text: 'Test the shop' }])
  })

  it('are none on a narrow one, nor for several steps in one', () => {
    const marks = [piece(100, 50, step(1, 'Test')), piece(200, 300, step(2, 'a'), step(3, 'b'))]
    expect(wordsOfRow(rowOf(), marks, undefined, place).words).toEqual([])
  })

  it('stay in sight on a piece that begins beside the panel', () => {
    const { words } = wordsOfRow(rowOf(), [piece(-4, 200, step(1, 'Test'))], undefined, place)
    expect(words[0]).toMatchObject({ x: 6, width: 184 })
  })
})

const said = (marks: Mark[]) => wordsOfRow(rowOf(), marks, undefined, place)

describe('the words of a wait', () => {
  it('stand in a long line, which leaves their place free', () => {
    const { words, gap } = said([wait(100, 400), piece(501, 40)])
    expect(words).toEqual([{ x: 116, y: 18, width: wide(LONG), tone: 'wait', text: LONG }])
    expect(gap).toEqual({ from: 110, to: 116 + wide(LONG) + 6 })
  })

  it('get shorter with the line', () => {
    const { words, gap } = said([wait(100, wide(SHORT) + 40), piece(300, 40)])
    expect(words[0]?.text).toBe(SHORT)
    expect(gap).not.toBeNull()
  })

  it('stand before a line that is shorter than they are', () => {
    const { words, gap } = said([wait(400, 40), piece(441, 40)])
    expect(words).toEqual([{ x: 394 - wide(LONG), y: 18, width: wide(LONG), tone: 'wait', text: LONG }])
    expect(gap).toBeNull()
  })

  it('are only the time in a line that has no room for more, nor any before it', () => {
    const { words, gap } = said([wait(10, wide(TIME) + 40), piece(100, 40)])
    expect(words[0]).toMatchObject({ x: 26, text: TIME })
    expect(gap).not.toBeNull()
  })

  it('are none where neither has the room, nor for a short wait that hardly shows', () => {
    expect(said([wait(20, 40), piece(61, 40)]).words).toEqual([])
    expect(said([{ ...wait(400, 10), seconds: 4 }, piece(411, 40)]).words).toEqual([])
  })

  it('are there for a long wait at any scale', () => {
    expect(said([wait(400, 10), piece(411, 40)]).words[0]?.text).toBe(LONG)
  })

  it('say what a job waits for', () => {
    const causes = (['queued', 'waiting', 'pending'] as const).map((status) =>
      causeOfWait(job({ id: 1, status })),
    )
    expect(causes).toEqual(['for a runner', 'for approval', 'for its turn'])
  })
})

describe('why a job did not do its work', () => {
  const WHY = 'after Browser tests failed'

  it('stands before its first bar', () => {
    const { words } = wordsOfRow(rowOf(), [piece(700, 6)], WHY, place)
    expect(words).toEqual([{ x: 694 - wide(WHY), y: 18, width: wide(WHY), tone: 'why', text: WHY }])
  })

  it('stands before the words of its wait', () => {
    const { words } = wordsOfRow(rowOf(), [wait(700, 40), piece(741, 6)], WHY, place)
    const [waited, why] = words
    expect(why?.text).toBe(WHY)
    expect((why?.x ?? 0) + wide(WHY)).toBeLessThan(waited?.x ?? 0)
  })

  it('stands behind its last bar where there is no room before the first', () => {
    const { words } = wordsOfRow(rowOf(), [piece(20, 6), piece(30, 10)], WHY, place)
    expect(words[0]).toMatchObject({ x: 46, text: WHY })
  })

  it('stands at the left for a job that never ran, cut where the panel ends', () => {
    const row = rowOf(job({ id: 1, conclusion: 'skipped' }))
    expect(wordsOfRow(row, [], WHY, place).words[0]).toMatchObject({ x: 16, width: wide(WHY) })
    expect(wordsOfRow(row, [], WHY, { ...place, width: 140 }).words[0]).toMatchObject({ x: 16, width: 118 })
  })

  it('is not said where the bars of the job are out of sight', () => {
    expect(wordsOfRow(rowOf(), [], WHY, place).words).toEqual([])
  })
})

describe('the step that broke a job', () => {
  const NAME = 'Run the browser tests'
  const failed = { ...step(1, NAME), conclusion: 'failure' as const }
  const row = rowOf({ ...ran, conclusion: 'failure', step_views: [step(2, 'Install'), failed] })
  const thin = (x: number): Mark[] => [piece(x, 6, failed)]
  const TEXT = `${NAME} failed`

  it('is named behind the bars where its own piece is too narrow for it', () => {
    const { words } = wordsOfRow(row, thin(100), undefined, place)
    expect(words).toEqual([{ x: 112, y: 18, width: wide(TEXT), tone: 'broken', text: TEXT }])
  })

  it('is named before the bars where there is no room behind them, and cut where there is none at all', () => {
    expect(wordsOfRow(row, thin(980), undefined, place).words[0]).toMatchObject({ x: 974 - wide(TEXT) })
    const { words } = wordsOfRow(row, thin(20), undefined, { ...place, width: 140 })
    expect(words[0]).toMatchObject({ x: 32, width: 102 })
  })

  it('is not named twice, nor in place of what failed before it', () => {
    const named: Mark = { ...piece(100, 300, failed), tone: 'fail' }
    expect(wordsOfRow(row, [named], undefined, place).words.map((w) => w.tone)).toEqual(['fail'])
    expect(wordsOfRow(row, thin(400), 'after Build failed', place).words.map((w) => w.tone)).toEqual(['why'])
  })
})

describe('an upright line', () => {
  const words = [
    { x: 100, y: 50, width: 80, tone: 'why', text: 'a' },
    { x: 100, y: 90, width: 80, tone: 'work', text: 'on a bar' },
  ] as const

  it('leaves out the words in its way, but not the bars, which cover it', () => {
    expect(linePast(120, { from: 0, to: 200 }, words)).toEqual([
      { from: 0, to: 41 },
      { from: 59, to: 200 },
    ])
  })

  it('is whole beside them', () => {
    expect(linePast(400, { from: 0, to: 200 }, words)).toEqual([{ from: 0, to: 200 }])
    expect(linePast(120, { from: 60, to: 200 }, words)).toEqual([{ from: 60, to: 200 }])
  })
})
