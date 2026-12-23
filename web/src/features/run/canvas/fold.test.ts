import { describe, expect, it } from 'vite-plus/test'
import type { JobView } from '../../../model/types'
import { job } from '../testViews'
import { failedIn, faceOf, FEW, nodesWith, stripsIn, WHOLE } from './fold'
import type { Box } from './plan'
import { EACH } from './useFilling'

const matrix = (jobs: number, over: (id: number) => Partial<JobView> = () => ({})): Box => ({
  id: 'test',
  name: 'test',
  legs: Array.from({ length: jobs }, (_, i) => ({
    job: job({ id: i + 1, ...over(i + 1) }),
    name: String(i + 1),
  })),
})

const fails =
  (...ids: number[]) =>
  (id: number): Partial<JobView> =>
    ids.includes(id) ? { conclusion: 'failure' } : {}

const rowsIn = (box: Box, open = false): number[] => faceOf(box, open).rows.map((l) => l.job.id)

describe('the jobs of a matrix that have a row', () => {
  it('are all of them while there are few, and nothing folds', () => {
    expect(rowsIn(matrix(WHOLE))).toHaveLength(WHOLE)
    expect(faceOf(matrix(WHOLE), false).fold).toBeNull()
  })

  it('are the ones that failed when there are many', () => {
    expect(rowsIn(matrix(WHOLE + 1, fails(3, 9)))).toEqual([3, 9])
    expect(rowsIn(matrix(200, fails(...Array.from({ length: 30 }, (_, i) => i + 1))))).toHaveLength(FEW)
  })

  it('are all of them when the reader opened it', () => {
    expect(rowsIn(matrix(200, fails(3)), true)).toHaveLength(200)
  })

  it('are none when nothing failed, and none of a job alone', () => {
    expect(rowsIn(matrix(200))).toEqual([])
    expect(rowsIn(matrix(1, fails(1)))).toEqual([])
  })
})

describe('how many failed', () => {
  it('counts also those without a row, and only while the matrix is folded', () => {
    const many = matrix(200, (id) => (id <= 30 ? { conclusion: 'failure' } : {}))
    expect(failedIn(faceOf(many, false))).toBe(30)
    expect(failedIn(faceOf(many, true))).toBe(0)
    expect(failedIn(faceOf(matrix(3, fails(1)), false))).toBe(0)
  })
})

describe('the strips the nodes draw', () => {
  const faces = [matrix(1), matrix(3), matrix(200), matrix(200, fails(3, 9))].map((b) => faceOf(b, false))

  it('are one for each row, and one for a node without rows', () => {
    expect(stripsIn(faces)).toBe(1 + 3 + 1 + 2)
  })

  it('tell how many nodes hold the first of them, the one they end in included', () => {
    expect([1, 2, 4, 5, 6, 40].map((strips) => nodesWith(faces, strips))).toEqual([1, 2, 2, 3, 4, 4])
  })

  it('are those of one frame for a large open matrix, so that what stands after it does not wait for all its rows', () => {
    const open = [matrix(256), matrix(1)].map((b) => faceOf(b, true))
    expect(stripsIn(open)).toBe(EACH + 1)
    expect(nodesWith(open, 2 * EACH)).toBe(2)
  })
})
