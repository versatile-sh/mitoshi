import { describe, expect, it } from 'vite-plus/test'
import type { JobView } from '../../../model/types'
import { job } from '../testViews'
import { faultsOf } from './faults'
import { faceOf, type Face } from './fold'
import type { GraphEdge } from './graph'
import type { Box } from './plan'
import { firstToRead, readableScale } from './reading'
import { detailAt, TEXT_SCALES, textScale } from './viewport'

const LETTER = 6.6

const FARTHEST = TEXT_SCALES[0]

const box = (name: string, ...jobs: Partial<JobView>[]): Box => ({
  id: name,
  name,
  legs: jobs.map((over, i) => ({
    job: job({ id: i + 1, name: `${name} ${i}`, duration_s: 708, ...over }),
    name: String(i),
  })),
})

const node = (name: string, ...jobs: Partial<JobView>[]): Face => faceOf(box(name, ...jobs), false)

const scaleOf = (...nodes: Face[]): number => readableScale(nodes, undefined)

const read = (boxes: Box[], links: GraphEdge[] = []): string | undefined =>
  firstToRead(boxes, faultsOf({ boxes, links }))

const isWhole = (name: string, z: number): boolean =>
  (14 + 8 + name.length * LETTER + 8 + '11m 48s'.length * LETTER) * textScale(z) <= 242

describe('the least scale at which a run can be read', () => {
  it('leaves every name whole beside its time, and is no larger than that needs', () => {
    const names = ['Browser tests', 'Docker image', 'Build']
    const z = scaleOf(...names.map((n) => node(n, {})))
    expect(names.every((n) => isWhole(n, z))).toBe(true)
    expect(isWhole('Browser tests', z * 0.99)).toBe(false)
  })

  it('leaves them whole also at every scale further in', () => {
    const z = scaleOf(node('Browser tests', {}))
    for (let near = z; near < 1.2; near += 0.01) expect(isWhole('Browser tests', near)).toBe(true)
  })

  it('is smaller where the names are short', () => {
    expect(scaleOf(node('Build', {}))).toBeLessThan(scaleOf(node('Browser tests', {})))
  })

  it('is the farthest one of all for names that always have the room', () => {
    expect(scaleOf(node('e2e', {}), node('lint', {}))).toBe(FARTHEST)
  })

  it('does not follow a name that no scale shows whole', () => {
    expect(scaleOf(node('Build', {}), node('x'.repeat(60), {}))).toBe(scaleOf(node('Build', {})))
  })

  it('is near enough for the names of the jobs of a matrix', () => {
    const z = scaleOf(node('test', {}, {}, {}))
    expect(z).toBeGreaterThan(FARTHEST ?? 1)
    expect(detailAt(z)).not.toBe('names')
  })

  it('leaves the room for a time that still grows', () => {
    const name = 'Browser tests'
    const runs = scaleOf(node(name, { status: 'in_progress', duration_s: 2 }))
    expect(runs).toBe(scaleOf(node(name, { duration_s: 3599 })))
    expect(runs).toBeGreaterThan(scaleOf(node(name, { duration_s: 2 })))
  })

  it('leaves the room for the button of a folded matrix', () => {
    const many = Array.from({ length: 300 }, () => ({}))
    const name = 'Integration tests'
    expect(scaleOf(node(name, ...many))).toBeGreaterThan(scaleOf(node(name, {})) * 0.7)
    expect(scaleOf(node(name, ...many))).toBeLessThanOrEqual(1)
  })
})

describe('the box to begin at', () => {
  const setup = box('setup', {})
  const crit = box('crit', { critical: true })
  const runs = box('runs', {}, { status: 'in_progress' })
  const broken = box('broken', {}, { conclusion: 'failure' })

  it('is the one that failed first, not one that failed because of it', () => {
    const gate = box('gate', { conclusion: 'failure' })
    expect(read([setup, gate, crit, runs, broken], [{ from: 'broken', to: 'gate' }])).toBe('broken')
  })

  it('is one that runs when none failed', () => {
    expect(read([setup, crit, runs])).toBe('runs')
  })

  it('is the first of the longest path in a run that is over', () => {
    expect(read([setup, crit])).toBe('crit')
    expect(read([setup])).toBe('setup')
    expect(read([])).toBeUndefined()
  })
})
