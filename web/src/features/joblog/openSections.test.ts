import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, StepView } from '../../model/types'
import { openByDefault } from './openSections'
import type { LogSection } from './types'

const step = (number: number, conclusion: Conclusion): StepView => ({
  number,
  name: `Step ${number}`,
  status: 'completed',
  conclusion,
  duration_s: 1,
  pct_of_job: 0,
  kind: 'other',
})

const sections = (...ended: Conclusion[]): LogSection[] =>
  ended.map((c, i) => ({ index: i, title: `Step ${i + 1}`, from: i, to: i + 1, step: step(i + 1, c) }))

const NONE: ReadonlySet<number> = new Set()

describe('openByDefault', () => {
  it('opens only the steps that hold a failing line or a note', () => {
    expect(openByDefault(sections('success', 'failure', 'success'), new Set([2]))).toEqual([
      false,
      false,
      true,
    ])
  })

  it('opens the first failed step when no line reads as a failure', () => {
    expect(openByDefault(sections('success', 'failure', 'failure'), NONE)).toEqual([false, true, false])
  })

  it('keeps the steps of a green log closed, so that the list of steps comes first', () => {
    expect(openByDefault(sections('success', 'success'), NONE)).toEqual([false, false])
  })

  it('opens a log that has one part only', () => {
    expect(openByDefault(sections('success'), NONE)).toEqual([true])
  })
})
