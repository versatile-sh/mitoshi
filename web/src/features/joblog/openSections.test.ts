import { describe, expect, it } from 'vite-plus/test'
import type { Conclusion, StepView } from '../../model/types'
import { openByDefault } from './openSections'
import type { LogSection } from './types'

const sections: LogSection[] = [
  { index: 0, title: 'Set up job', from: 0, to: 3 },
  { index: 1, title: 'Run tests', from: 3, to: 9 },
  { index: 2, title: 'Post checkout', from: 9, to: 11 },
]

const step = (number: number, name: string, conclusion: Conclusion): StepView => ({
  number,
  name,
  status: 'completed',
  conclusion,
  duration_s: 1,
  pct_of_job: 0,
  kind: 'other',
})

describe('openByDefault', () => {
  describe('with a section that holds a failing line', () => {
    it('opens only the flagged sections', () => {
      const open = openByDefault({ sections, steps: [], flagged: new Set([1]), lineCount: 11 })
      expect(open).toEqual([false, true, false])
    })
  })

  describe('with no flagged line and a failed step', () => {
    const steps = [step(1, 'Set up job', 'success'), step(2, 'Run tests', 'failure'), step(3, 'Post checkout', 'success')]

    it('opens the first failed step even in a long log', () => {
      const open = openByDefault({ sections, steps, flagged: new Set(), lineCount: 5000 })
      expect(open).toEqual([false, true, false])
    })

    it('opens only the failed step in a short log too', () => {
      const open = openByDefault({ sections, steps, flagged: new Set(), lineCount: 11 })
      expect(open).toEqual([false, true, false])
    })

    it('opens the first one when two steps failed', () => {
      const two = [step(1, 'Set up job', 'failure'), step(2, 'Run tests', 'failure'), step(3, 'Post checkout', 'success')]
      const open = openByDefault({ sections, steps: two, flagged: new Set(), lineCount: 11 })
      expect(open).toEqual([true, false, false])
    })
  })

  describe('with nothing flagged and no failed step', () => {
    it('opens every section of a short log', () => {
      expect(openByDefault({ sections, steps: [], flagged: new Set(), lineCount: 11 })).toEqual([true, true, true])
    })

    it('keeps every section of a long log closed', () => {
      expect(openByDefault({ sections, steps: [], flagged: new Set(), lineCount: 5000 })).toEqual([false, false, false])
    })
  })
})
