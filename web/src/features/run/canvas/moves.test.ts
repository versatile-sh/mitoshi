import { describe, expect, it } from 'vite-plus/test'
import type { JobView } from '../../../model/types'
import { job } from '../testViews'
import { faceOf, type Face } from './fold'
import type { Layout } from './layout'
import { jobTowards, spotOf, spotsOf } from './moves'
import { columnWidth, HEAD, LEG, sizeOf } from './node'

const face = (id: string, first: number, jobs: number, failed: readonly number[] = [], open = false): Face =>
  faceOf(
    {
      id,
      name: id,
      legs: Array.from({ length: jobs }, (_, i) => {
        const over: Partial<JobView> = failed.includes(first + i) ? { conclusion: 'failure' } : {}
        return { job: job({ id: first + i, ...over }), name: String(i) }
      }),
    },
    open,
  )

const inColumns = (...columns: Face[][]): Layout => {
  const boxes = new Map(
    columns.flatMap((column, x) => {
      let y = 0
      return column.map((f) => {
        const at = { ...sizeOf(f, false), x: x * 400, y }
        y += at.height + 16
        return [f.id, at] as const
      })
    }),
  )
  return { boxes, wires: [], width: 0, height: 0 }
}

describe('where the jobs stand', () => {
  const alone = face('build', 1, 1)
  const small = face('race', 10, 3)
  const large = face('test', 100, 40, [120, 130])
  const quiet = face('fuzz', 200, 40)
  const faces = [alone, small, large, quiet]
  const spots = spotsOf(faces, inColumns([alone], [small, large], [quiet]))

  it('is their node when they are alone, and a row of their own in a matrix', () => {
    expect(spots.find((s) => s.job === 1)).toMatchObject({
      box: 'build',
      x: 0,
      y: 0,
      width: columnWidth(alone),
    })
    expect(spots.filter((s) => s.box === 'race').map((s) => s.y)).toEqual([HEAD, HEAD + LEG, HEAD + 2 * LEG])
  })

  it('is one place for a folded matrix, or one for each of its jobs that failed', () => {
    expect(spots.filter((s) => s.box === 'test').map((s) => s.job)).toEqual([120, 130])
    expect(spots.filter((s) => s.box === 'fuzz')).toHaveLength(1)
  })

  it('is one below the other, column after column, in a large matrix that is open', () => {
    const open = face('test', 1, 40, [], true)
    const layout = inColumns([open])
    const rows = spotsOf([open], layout)
    const { width = 0, height = 0 } = layout.boxes.get('test') ?? {}
    const lines = rows.filter((s) => s.x === 0).length
    expect(rows).toHaveLength(40)
    expect(rows[lines]).toMatchObject({ x: columnWidth(open), y: HEAD })
    expect(rows.every((s) => s.x + s.width <= width && s.y + s.height <= height)).toBe(true)
  })

  it('is their matrix while it is folded over them', () => {
    expect(spotOf(120, faces, spots)?.job).toBe(120)
    expect(spotOf(121, faces, spots)?.box).toBe('test')
    expect(spotOf(239, faces, spots)?.box).toBe('fuzz')
    expect(spotOf(999, faces, spots)).toBeUndefined()
    expect(spotOf(null, faces, spots)).toBeUndefined()
  })
})

describe('the arrows', () => {
  const plan = face('plan', 1, 1)
  const lint = face('lint', 2, 1)
  const race = face('race', 10, 3)
  const report = face('report', 20, 1)
  const spots = spotsOf([plan, lint, race, report], inColumns([plan], [lint, race], [report]))
  const links = [
    { from: 'plan', to: 'race' },
    { from: 'race', to: 'report' },
  ]
  const towards = (from: number, key: Parameters<typeof jobTowards>[1]) => jobTowards(from, key, spots, links)

  it('go along the links to the right and to the left', () => {
    expect(towards(1, 'ArrowRight')).toBe(10)
    expect(towards(11, 'ArrowRight')).toBe(20)
    expect(towards(20, 'ArrowLeft')).toBe(10)
  })

  it('go through a column up and down, from one node into the next', () => {
    expect(towards(2, 'ArrowDown')).toBe(10)
    expect(towards(10, 'ArrowDown')).toBe(11)
    expect(towards(10, 'ArrowUp')).toBe(2)
  })

  it('stay at an edge', () => {
    expect(towards(1, 'ArrowLeft')).toBe(1)
    expect(towards(12, 'ArrowDown')).toBe(12)
  })
})
