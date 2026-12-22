import { describe, expect, it } from 'vite-plus/test'
import { failedPath, innerCount, rowsAboveFailure, stepTree, type StepNode } from './stepPath'

const steps = (...list: [depth: number, failed?: boolean][]) =>
  list.map(([depth, failed = false]) => ({ depth, failed }))

type Shape = [at: number, inner: Shape[]]
const shape = (nodes: readonly StepNode<{ depth: number; failed: boolean }>[]): Shape[] =>
  nodes.map((n) => [n.at, shape(n.inner)])

describe('stepTree', () => {
  it('puts a step inside the nearest one before it that is less deep', () => {
    expect(shape(stepTree(steps([0], [1], [2], [1], [0])))).toEqual([
      [
        0,
        [
          [1, [[2, []]]],
          [3, []],
        ],
      ],
      [4, []],
    ])
  })

  it('keeps every step of a list that starts deep or skips a depth', () => {
    expect(shape(stepTree(steps([2], [1], [3], [2], [0])))).toEqual([
      [0, []],
      [
        1,
        [
          [2, []],
          [3, []],
        ],
      ],
      [4, []],
    ])
  })

  it('counts the steps inside at any depth', () => {
    expect(stepTree(steps([0], [1], [2], [1], [0])).map(innerCount)).toEqual([3, 0])
  })
})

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

  it('prefers the step that failed to a failure that a passed step got over', () => {
    expect(failedPath(steps([0], [1, true], [0, true]))).toEqual([2])
    expect(failedPath(steps([0], [1, true], [0]))).toEqual([0, 1])
  })

  it('is empty when no step failed', () => {
    expect(failedPath(steps([0], [1]))).toEqual([])
    expect(failedPath([])).toEqual([])
  })
})

describe('rowsAboveFailure', () => {
  it('counts the closed rows before the step and the open rows it is in', () => {
    expect(rowsAboveFailure(steps([0], [1], [0], [0, true]))).toBe(2)
    expect(rowsAboveFailure(steps([0], [1], [0, true], [1], [1, true]))).toBe(3)
  })

  it('is zero when the first step failed or none did', () => {
    expect(rowsAboveFailure(steps([0, true], [0]))).toBe(0)
    expect(rowsAboveFailure(steps([0], [1]))).toBe(0)
  })
})
