import { describe, expect, it } from 'vite-plus/test'
import demo from '../../../public/demo/tuning/whatif/web-shop-ci.json'
import {
  answerOf,
  axisTicks,
  editLabel,
  editOf,
  editsOf,
  editText,
  errorLine,
  holds,
  ideaTitle,
  lanesOf,
  machineCounts,
  offered,
  readWhatIf,
  sameEdits,
  toggled,
  withEdit,
  withoutEdit,
  type Edit,
} from './whatif'

const model = readWhatIf(demo)

describe('an edit', () => {
  const all: Edit[] = [
    { kind: 'shards', job: 'e2e: chrome', n: 8 },
    { kind: 'cache', job: 'unit' },
    { kind: 'runner', job: 'unit', arg: 'linux-4-cores' },
    { kind: 'undep', job: 'a:b', arg: 'c%3Ad' },
    { kind: 'drop', job: 'unit', arg: 'Run npm ci: all' },
    { kind: 'split', job: 'unit', arg: 'Lint & format' },
    { kind: 'merge', job: 'lint', arg: 'unit' },
  ]
  it.each(all.map((e) => [e.kind, e] as const))(
    '%s reads back what it writes, with any name in it',
    (_, e) => {
      expect(editOf(editText(e))).toEqual(e)
      expect(editLabel(e)).not.toMatch(/undefined/)
    },
  )
  it('is none when it is not one', () => {
    for (const t of [
      '',
      'cache',
      'cache:',
      'cache:unit:extra',
      'shards:unit',
      'shards:unit:0',
      'shards:unit:999',
      'shards:unit:-1',
      'shards:unit:2:3',
      'delete:unit:x',
      '__proto__:unit:x',
      'cache:%E0%A4%A',
    ])
      expect(editOf(t), t).toBeNull()
    expect(editsOf(['cache:unit', 'nonsense', 'shards:unit:4'])).toHaveLength(2)
  })
})

describe('a set of changes', () => {
  const four: Edit = { kind: 'shards', job: 'unit', n: 4 }
  const eight: Edit = { kind: 'shards', job: 'unit', n: 8 }
  const cache: Edit = { kind: 'cache', job: 'unit' }
  it('puts a change in the place of the one it contradicts', () => {
    expect(withEdit([four, cache], eight)).toEqual([cache, eight])
    expect(withoutEdit([four, cache], eight)).toEqual([cache])
    const drop: Edit = { kind: 'drop', job: 'unit', arg: 'lint' }
    const split: Edit = { kind: 'split', job: 'unit', arg: 'lint' }
    expect(withEdit([drop], split)).toEqual([split])
    expect(withEdit([drop], { ...split, arg: 'test' })).toHaveLength(2)
    expect(withEdit([four], { ...eight, job: 'e2e' })).toHaveLength(2)
  })
  it('is the same in any order', () => {
    expect(sameEdits([four, cache], [cache, four])).toBe(true)
    expect(sameEdits([four], [eight])).toBe(false)
    expect(holds([four, cache], [cache])).toBe(true)
    expect(holds([four], [cache])).toBe(false)
  })
  it('takes an idea in and out', () => {
    expect(toggled([cache], [four])).toEqual([cache, four])
    expect(toggled([cache, four], [four])).toEqual([cache])
  })
})

describe('the answer to a set of changes', () => {
  it('is today while nothing is changed', () => {
    expect(answerOf(model, [])).toEqual({ after: null, assumptions: [] })
  })
  it('is there for every change the sample offers, with its assumptions', () => {
    for (const r of model.recorded) {
      const edits = editsOf(r.edits)
      expect(edits).toHaveLength(r.edits.length)
      expect(offered(model, edits, true)).toBe(true)
      expect(answerOf(model, edits)?.after?.wallS).toBeGreaterThan(0)
      expect(answerOf(model, edits)?.assumptions.length).toBeGreaterThan(0)
    }
  })
  it('is none for a change nobody recorded, which only a server can answer', () => {
    const odd: Edit[] = [{ kind: 'shards', job: 'unit', n: 63 }]
    expect(answerOf(model, odd)).toBeNull()
    expect(offered(model, odd, true)).toBe(false)
    expect(offered(model, odd, false)).toBe(true)
  })
  it('is the plan of the server on a server', () => {
    const live = { ...model, recorded: [], edits: ['cache:unit'], after: model.today }
    expect(answerOf(live, [{ kind: 'cache', job: 'unit' }])?.after).toBe(model.today)
  })
})

describe('the ideas of the sample', () => {
  it('give the time they promise', () => {
    for (const i of model.ideas) {
      const after = answerOf(model, editsOf(i.edits))?.after
      expect(ideaTitle(i)).not.toMatch(/undefined/)
      expect(after, i.kind).toBeTruthy()
      if (after && model.today) expect(model.today.wallS - after.wallS, i.kind).toBeCloseTo(i.wallS, 0)
    }
  })
})

describe('lanesOf', () => {
  it('has one lane for each job, in the order they start, with new jobs last', () => {
    const lanes = lanesOf(model.today, null)
    expect(new Set(lanes.map((l) => l.id)).size).toBe(lanes.length)
    const starts = lanes.map((l) => l.now?.startS ?? 0)
    expect(starts).toEqual(starts.toSorted((a, b) => a - b))
    const leg = model.today?.legs[0]
    if (!leg || !model.today) throw new Error('no legs')
    const more = lanesOf(model.today, { ...model.today, legs: [...model.today.legs, { ...leg, job: 'new' }] })
    expect(more.at(-1)).toMatchObject({ id: 'new', now: null })
  })
  it('counts the machines of a job and keeps its first start and last end', () => {
    const { today } = model
    const one = today?.legs.find((l) => l.job === 'browser')
    if (!today || !one) throw new Error('no browser tests')
    const of = (legs: typeof today.legs) =>
      lanesOf({ ...today, legs: [...today.legs, ...legs] }, null).find((l) => l.id === 'browser')?.now
    expect(of([])).toMatchObject({ machines: 1, critical: true })
    const early = { ...one, startS: one.startS - 10, endS: one.endS - 200, critical: false }
    const late = { ...one, startS: one.startS + 5, endS: one.endS + 60, critical: false }
    expect(of([early, late])).toMatchObject({
      machines: 3,
      startS: early.startS,
      endS: late.endS,
      critical: true,
    })
    expect(lanesOf(null, null)).toEqual([])
  })
})

describe('axisTicks', () => {
  it('has round marks, few enough to read', () => {
    for (const max of [1, 47, 600, 1156, 9000, 90_000, 5_000_000]) {
      const ticks = axisTicks(max)
      expect(ticks[0]).toBe(0)
      expect(ticks.length, String(max)).toBeLessThanOrEqual(7)
      expect(ticks.at(-1)).toBeLessThanOrEqual(max)
    }
  })
})

describe('machineCounts', () => {
  it('has today and the ideas among the choices, inside what the model takes', () => {
    expect(machineCounts(11, [13, 900, 0])).toEqual(expect.arrayContaining([11, 13]))
    expect(Math.max(...machineCounts(11, [900]))).toBe(64)
    expect(Math.min(...machineCounts(0, [0]))).toBe(1)
  })
})

describe('the error of the model', () => {
  it('is always said, and never as nothing', () => {
    expect(errorLine(model.check)).toContain(`${model.check.runs} runs`)
    expect(errorLine({ ...model.check, runs: 1, replayPct: 0 })).toMatch(
      /^Worked out from its jobs, the duration of 1 run comes within 0\.1%/,
    )
  })
})

describe('readWhatIf', () => {
  it('reads a broken answer as a workflow without a model', () => {
    const w = readWhatIf({ jobs: [{ id: 'a', steps: [{ kind: 'x' }] }], newest: { id: -1 }, today: 'soon' })
    expect(w.newest).toBeNull()
    expect(w.jobs[0]).toMatchObject({ name: 'a', needs: [], runners: [] })
    expect(w.jobs[0]?.steps[0]?.kind).toBe('other')
    expect(w.after).toBeNull()
  })
})
