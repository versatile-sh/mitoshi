import { describe, expect, it } from 'vite-plus/test'
import {
  actAt,
  actsOf,
  frameAt,
  levelsOf,
  momentsOf,
  nextMoment,
  openingStep,
  pageAt,
  spotAt,
  stepBy,
  stripOf,
  totalOf,
} from './model'
import { replay, step } from './testData'

const steps = [
  step({ kind: 'hook', name: 'Before', start_ms: 0, end_ms: 50 }),
  step({ kind: 'group', name: 'Pay', start_ms: 50, end_ms: 9000 }),
  step({ parent: 2, start_ms: 60, end_ms: 100, before: 1, after: 2 }),
  step({ parent: 2, start_ms: 100, end_ms: 140, before: 3, after: 3 }),
  step({
    parent: 2,
    kind: 'assert',
    name: 'Expect',
    start_ms: 200,
    end_ms: 5200,
    before: 4,
    after: 5,
    error: 'no',
  }),
]
const acts = actsOf(steps)

describe('the steps of a replay', () => {
  it('are those that do or check something, or all of them when none does', () => {
    expect(acts).toEqual([3, 4, 5])
    expect(actsOf(steps.slice(0, 2))).toEqual([1, 2])
    expect(actsOf([])).toEqual([])
  })

  it('open at the one the address names, else at the one that failed, else at the last', () => {
    expect(openingStep({ steps, failed: 5 }, 2)).toBe(2)
    expect(openingStep({ steps, failed: 5 }, 0)).toBe(5)
    expect(openingStep({ steps, failed: 5 }, 99)).toBe(5)
    expect(openingStep({ steps, failed: 0 }, 0)).toBe(5)
    expect(openingStep({ steps: [], failed: 0 }, 3)).toBe(0)
  })

  it('are walked one by one and end at the first and at the last', () => {
    expect(stepBy(acts, 3, 1)).toBe(4)
    expect(stepBy(acts, 3, -1)).toBe(3)
    expect(stepBy(acts, 5, 1)).toBe(5)
    expect(stepBy(acts, 2, 1)).toBe(3)
  })

  it('know how deep they lie, also when a parent is broken', () => {
    expect(levelsOf(steps)).toEqual([0, 0, 1, 1, 1])
    expect(levelsOf([step({ parent: 1 }), step({ parent: 9 }), step({ parent: -1 })])).toEqual([0, 0, 0])
  })
})

describe('a moment of the time line', () => {
  it('belongs to the last step that had begun, before it until it ended', () => {
    expect(actAt(steps, acts, 0)).toBe(3)
    expect(spotAt(steps, acts, 120)).toEqual({ step: 4, before: true })
    expect(spotAt(steps, acts, 150)).toEqual({ step: 4, before: false })
    expect(spotAt(steps, acts, 8000)).toEqual({ step: 5, before: false })
  })

  it('shows the last picture that was taken until then', () => {
    const frames = [10, 20, 30].map((at_ms) => ({ at_ms, width: 1, height: 1 }))
    expect([0, 10, 19, 20, 99].map((ms) => frameAt(frames, ms))).toEqual([1, 1, 1, 2, 3])
    expect(frameAt([], 5)).toBe(0)
    expect(stripOf(frames, 40, 4)).toEqual([1, 1, 2, 3])
    expect(stripOf([], 40, 4)).toEqual([])
  })

  it('has the page of its side, or the only page the step has', () => {
    expect(pageAt(steps, { step: 3, before: true })).toBe(1)
    expect(pageAt(steps, { step: 3, before: false })).toBe(2)
    expect(pageAt([step({ after: 7 })], { step: 1, before: true })).toBe(7)
    expect(pageAt(steps, { step: 0, before: false })).toBe(0)
  })

  it('is always on the time line, which is never shorter than what is drawn on it', () => {
    expect(totalOf(replay())).toBe(1000)
    expect(totalOf(replay({ duration_ms: 0 }))).toBe(1)
    expect(totalOf(replay({ duration_ms: 10, steps }))).toBe(5200)
  })
})

describe('the film', () => {
  const moments = momentsOf(steps, acts)

  it('shows both sides of a step, and once a step that changed nothing', () => {
    expect(moments.map((m) => `${m.step}${m.before ? 'b' : 'a'}`)).toEqual(['3b', '3a', '4a', '5b', '5a'])
  })

  it('waits as long as the test did, never too short to see and never over a second', () => {
    expect(nextMoment(moments, { step: 3, before: true })).toEqual({
      spot: { step: 3, before: false },
      wait: 120,
    })
    expect(nextMoment(moments, { step: 5, before: true })?.wait).toBe(1000)
    expect(nextMoment(moments, { step: 5, before: false })).toBeNull()
  })

  it('goes on from a place that is not in it', () => {
    expect(nextMoment(moments, { step: 1, before: false })).toEqual({
      spot: { step: 3, before: true },
      wait: 0,
    })
    expect(nextMoment([], { step: 1, before: false })).toBeNull()
  })
})
