import { describe, expect, it } from 'vite-plus/test'
import { failedPath } from './stepPath'

const steps = (...list: [depth: number, failed?: boolean][]) =>
  list.map(([depth, failed = false]) => ({ depth, failed }))

describe('failedPath', () => {
  it('goes from the outermost step to the one that failed by itself', () => {
    expect(failedPath(steps([0], [1], [0, true], [1], [1, true], [2, true], [0]))).toEqual([2, 4, 5])
  })

  it('passes over the siblings and the closed groups before it', () => {
    expect(failedPath(steps([0], [1], [2], [1], [2], [2, true]))).toEqual([0, 3, 5])
  })

  it('takes the first failure, not the clean-up that failed after it', () => {
    expect(failedPath(steps([0], [0, true], [0, true], [1, true]))).toEqual([1])
  })

  it('is empty when no step failed', () => {
    expect(failedPath(steps([0], [1]))).toEqual([])
    expect(failedPath([])).toEqual([])
  })
})
